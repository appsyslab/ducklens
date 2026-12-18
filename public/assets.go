package public

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"html"
	"html/template"
	"io/fs"
	"slices"
	"strings"
	"sync"

	"go.laravel.com/vite"
)

//go:embed all:build
var buildFiles embed.FS

// BuildFS exposes the embedded Vite build directory (public/build).
// In clean checkouts without prebuilt assets it contains only .gitkeep;
// in release binaries built after `npm run build` it contains manifest.json
// and the hashed assets/ bundle.
var BuildFS, _ = fs.Sub(buildFiles, "build")

type manifestChunk struct {
	File      string   `json:"file"`
	CSS       []string `json:"css"`
	Imports   []string `json:"imports"`
	Integrity string   `json:"integrity"`
}

type embeddedManifest struct {
	chunks    map[string]manifestChunk
	integrity map[string]string
	hash      string
}

var (
	manifestOnce   sync.Once
	cachedManifest *embeddedManifest
)

func loadEmbeddedManifest() *embeddedManifest {
	manifestOnce.Do(func() {
		cachedManifest = parseManifestFS(BuildFS)
	})
	return cachedManifest
}

func parseManifestFS(fsys fs.FS) *embeddedManifest {
	if fsys == nil {
		return nil
	}
	var raw []byte
	var err error
	for _, candidate := range []string{".vite/manifest.json", "manifest.json"} {
		raw, err = fs.ReadFile(fsys, candidate)
		if err == nil && len(raw) > 0 {
			break
		}
	}
	if err != nil || len(raw) == 0 {
		return nil
	}
	var chunks map[string]manifestChunk
	if err := json.Unmarshal(raw, &chunks); err != nil || len(chunks) == 0 {
		return nil
	}
	integrity := make(map[string]string)
	for _, c := range chunks {
		if c.Integrity != "" {
			integrity[c.File] = c.Integrity
		}
	}
	h := fnv.New64a()
	_, _ = h.Write(raw)
	return &embeddedManifest{
		chunks:    chunks,
		integrity: integrity,
		hash:      fmt.Sprintf("%016x", h.Sum64()),
	}
}

// HasEmbeddedManifest reports whether this binary embeds a compiled Vite build manifest.
func HasEmbeddedManifest() bool {
	return loadEmbeddedManifest() != nil
}

// EmbeddedManifestHash returns the hex hash of the embedded Vite manifest, or "" if none is embedded.
func EmbeddedManifestHash() string {
	m := loadEmbeddedManifest()
	if m == nil {
		return ""
	}
	return m.hash
}

// EmbeddedViteTags renders <link> and <script> tags for entries using the embedded Vite manifest.
func EmbeddedViteTags(ctx context.Context, entries ...string) (template.HTML, error) {
	m := loadEmbeddedManifest()
	if m == nil {
		return "", vite.ErrNoManifest
	}
	return renderManifestTags(ctx, m, entries...)
}

// EmbeddedViteAsset resolves the public /build/... URL for a single asset from the embedded manifest.
func EmbeddedViteAsset(assetPath string) (string, error) {
	m := loadEmbeddedManifest()
	if m == nil {
		return "", vite.ErrNoManifest
	}
	key := strings.TrimPrefix(assetPath, "/")
	c, ok := m.chunks[key]
	if !ok {
		return "", fmt.Errorf("vite: %s isn't in the embedded manifest", key)
	}
	return "/build/" + strings.TrimPrefix(c.File, "/"), nil
}

func renderManifestTags(ctx context.Context, m *embeddedManifest, entries ...string) (template.HTML, error) {
	nonce := vite.CSPNonce(ctx)
	var stylesheets, preloads, scripts []string
	for _, entry := range entries {
		c, ok := m.chunks[entry]
		if !ok {
			return "", fmt.Errorf("vite: %s isn't in the embedded manifest", entry)
		}
		collectChunks(m.chunks, entry, map[string]bool{}, &stylesheets, &preloads)
		if isCSSFile(c.File) {
			stylesheets = appendUniqueStr(stylesheets, c.File)
		} else {
			scripts = appendUniqueStr(scripts, c.File)
		}
	}

	var tags []string
	for _, file := range stylesheets {
		href := "/build/" + strings.TrimPrefix(file, "/")
		tags = append(tags, `<link rel="stylesheet" href="`+html.EscapeString(href)+`"`+tagAttrs(m.integrity[file], nonce)+`>`)
	}
	for _, file := range preloads {
		if !slices.Contains(scripts, file) {
			href := "/build/" + strings.TrimPrefix(file, "/")
			tags = append(tags, `<link rel="modulepreload" href="`+html.EscapeString(href)+`"`+tagAttrs(m.integrity[file], nonce)+`>`)
		}
	}
	for _, file := range scripts {
		src := "/build/" + strings.TrimPrefix(file, "/")
		tags = append(tags, `<script type="module" src="`+html.EscapeString(src)+`"`+tagAttrs(m.integrity[file], nonce)+`></script>`)
	}
	return template.HTML(strings.Join(tags, "\n")), nil
}

func collectChunks(chunks map[string]manifestChunk, key string, visited map[string]bool, stylesheets, preloads *[]string) {
	if visited[key] {
		return
	}
	visited[key] = true
	c, ok := chunks[key]
	if !ok {
		return
	}
	for _, imp := range c.Imports {
		if dep, ok := chunks[imp]; ok {
			*preloads = appendUniqueStr(*preloads, dep.File)
		}
		collectChunks(chunks, imp, visited, stylesheets, preloads)
	}
	for _, css := range c.CSS {
		*stylesheets = appendUniqueStr(*stylesheets, css)
	}
}

func isCSSFile(p string) bool {
	for _, ext := range []string{".css", ".scss", ".sass", ".less", ".styl", ".pcss"} {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	return false
}

func appendUniqueStr(items []string, item string) []string {
	if slices.Contains(items, item) {
		return items
	}
	return append(items, item)
}

func tagAttrs(integrity, nonce string) string {
	var attrs string
	if integrity != "" {
		attrs += ` integrity="` + html.EscapeString(integrity) + `"`
	}
	if nonce != "" {
		attrs += ` nonce="` + html.EscapeString(nonce) + `"`
	}
	return attrs
}
