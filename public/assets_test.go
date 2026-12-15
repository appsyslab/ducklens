package public

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"go.laravel.com/vite"
)

func TestParseManifestFSAndRenderTags(t *testing.T) {
	memFS := fstest.MapFS{
		"manifest.json": &fstest.MapFile{
			Data: []byte(`{
				"resources/css/app.css": {
					"file": "assets/app-abc123.css",
					"src": "resources/css/app.css"
				},
				"resources/js/app.tsx": {
					"file": "assets/app-def456.js",
					"src": "resources/js/app.tsx",
					"imports": ["_vendor-xyz.js"],
					"css": ["assets/extra-111.css"]
				},
				"_vendor-xyz.js": {
					"file": "assets/vendor-xyz.js"
				}
			}`),
		},
	}

	m := parseManifestFS(memFS)
	if m == nil {
		t.Fatal("expected parsed manifest")
	}
	if m.hash == "" {
		t.Fatal("expected non-empty manifest hash")
	}

	ctx := vite.WithCSPNonce(context.Background(), "nonce123")
	tags, err := renderManifestTags(ctx, m, "resources/css/app.css", "resources/js/app.tsx")
	if err != nil {
		t.Fatalf("renderManifestTags failed: %v", err)
	}

	got := string(tags)
	for _, want := range []string{
		`<link rel="stylesheet" href="/build/assets/app-abc123.css" nonce="nonce123">`,
		`<link rel="stylesheet" href="/build/assets/extra-111.css" nonce="nonce123">`,
		`<link rel="modulepreload" href="/build/assets/vendor-xyz.js" nonce="nonce123">`,
		`<script type="module" src="/build/assets/app-def456.js" nonce="nonce123"></script>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected tags to contain %q, got:\n%s", want, got)
		}
	}
}

func TestParseManifestFS_EmptyReturnsNil(t *testing.T) {
	emptyFS := fstest.MapFS{
		".gitkeep": &fstest.MapFile{Data: nil},
	}
	if m := parseManifestFS(emptyFS); m != nil {
		t.Fatalf("expected nil manifest for empty FS, got %+v", m)
	}
}
