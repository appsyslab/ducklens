package bootstrap

import (
	"maps"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/commands"
	"github.com/appsyslab/ducklens/database/migrations"
	"github.com/appsyslab/ducklens/models"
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
			Health: "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:          share,
				ErrorPage:      "Error",
				EncryptHistory: true,
			})
		},
		Views: resources.Views,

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
