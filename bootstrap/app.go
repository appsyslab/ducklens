package bootstrap

import (
	"context"
	"errors"
	"html/template"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/vite"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/commands"
	"github.com/appsyslab/ducklens/database/migrations"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/public"
	"github.com/appsyslab/ducklens/resources"
	"github.com/appsyslab/ducklens/routes"
	"github.com/appsyslab/ducklens/services"
)

var (
	shareHooksMu sync.RWMutex
	shareHooks   []func(r *web.Request) (inertia.Props, error)
)

// RegisterSharedProps registers a hook whose returned Inertia props are merged
// into every page response (used by extension packages such as ducklens-cloud
// to inject optional SaaS UI props like orgName, plan, billingUrl, and teamUrl).
func RegisterSharedProps(fn func(r *web.Request) (inertia.Props, error)) {
	if fn == nil {
		return
	}
	shareHooksMu.Lock()
	defer shareHooksMu.Unlock()
	shareHooks = append(shareHooks, fn)
}

func Options(packages ...laravel.Package) laravel.Options {
	return laravel.Options{
		Packages: packages,
		Routes: laravel.Routes{
			Web:    routes.Web,
			API:    routes.API,
			Bare:   registerEmbeddedAssets,
			Health: "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(securityHeadersMiddleware())
			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:          share,
				Version:        assetVersion,
				ErrorPage:      "Error",
				EncryptHistory: true,
			})
		},
		Views:     resources.Views,
		ViewFuncs: embeddedViteViewFuncs,

		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver},
		Migrations: migrations.All,
		Commands:   []laravel.Command{&commands.SetupCommand{}},

		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	registrationEnabled := true
	pythonEnabled := true
	if svc := services.From(r); svc != nil {
		registrationEnabled = svc.Security.RegistrationEnabled
		pythonEnabled = svc.Security.PythonEnabled
	}

	props := inertia.Props{
		"name":                config.From(r).App.Name,
		"status":              r.Session().Get("status"),
		"auth.user":           models.CurrentUser(r),
		"registrationEnabled": registrationEnabled,
		"pythonEnabled":       pythonEnabled,
	}

	shareHooksMu.RLock()
	hooks := append([]func(r *web.Request) (inertia.Props, error){}, shareHooks...)
	shareHooksMu.RUnlock()

	for _, hook := range hooks {
		extra, err := hook(r)
		if err != nil {
			return nil, err
		}
		maps.Copy(props, extra)
	}
	return props, nil
}

func securityHeadersMiddleware() web.Middleware {
	const csp = "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com data:; img-src 'self' data: blob:; connect-src 'self' ws: wss:; object-src 'none'; base-uri 'self'; frame-ancestors 'self'"
	return web.WrapMiddleware(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
			h.Set("Content-Security-Policy", csp)
			next.ServeHTTP(w, r)
		})
	})
}

func assetVersion(r *web.Request) string {
	if hash, err := vite.From(r).ManifestHash(); err == nil && hash != "" {
		return hash
	}
	return public.EmbeddedManifestHash()
}

func embeddedViteViewFuncs(ctx context.Context) template.FuncMap {
	return template.FuncMap{
		"vite": func(entries ...string) (template.HTML, error) {
			tags, err := vite.From(ctx).Tags(ctx, entries...)
			if err == nil {
				return tags, nil
			}
			if errors.Is(err, vite.ErrNoManifest) && public.HasEmbeddedManifest() {
				return public.EmbeddedViteTags(ctx, entries...)
			}
			return "", err
		},
		"viteAsset": func(assetPath string) (string, error) {
			url, err := vite.From(ctx).Asset(assetPath)
			if err == nil {
				return url, nil
			}
			if errors.Is(err, vite.ErrNoManifest) && public.HasEmbeddedManifest() {
				return public.EmbeddedViteAsset(assetPath)
			}
			return "", err
		},
	}
}

func registerEmbeddedAssets(router *routing.Router, cfg *config.Config) {
	if !public.HasEmbeddedManifest() || public.BuildFS == nil {
		return
	}
	diskBuildDir := cfg.App.PublicPath("build")
	router.Get("/build/{path...}", web.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(r.URL.Path, "/build/")), "/")
		if rel == "" || rel == "." || strings.HasPrefix(rel, "..") {
			http.NotFound(w, r)
			return
		}
		// Prefer on-disk build files when present (e.g. local development rebuilds).
		if diskBuildDir != "" {
			diskPath := filepath.Join(diskBuildDir, filepath.FromSlash(rel))
			if info, err := os.Stat(diskPath); err == nil && !info.IsDir() {
				http.ServeFile(w, r, diskPath)
				return
			}
		}
		info, err := fs.Stat(public.BuildFS, rel)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(rel, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeFileFS(w, r, public.BuildFS, rel)
	})))
}
