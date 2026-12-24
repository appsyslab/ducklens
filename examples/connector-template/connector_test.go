package connector

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"

	"github.com/appsyslab/ducklens/duckengine"
)

func TestTemplateConnectorLifecycle(t *testing.T) {
	Register()
	RegisterEnvParser()

	baseDir := filepath.Join(t.TempDir(), "template-ws")
	backend, err := duckengine.NewStorageBackend(duckengine.StorageConfig{
		Mode:    ModeName,
		DataDir: baseDir,
		Extra: map[string]any{
			extraKeyExternalOK: true,
		},
	})
	if err != nil {
		t.Fatalf("NewStorageBackend(%q) failed: %v", ModeName, err)
	}
	if backend.Mode() != ModeName {
		t.Fatalf("Mode() = %q, want %q", backend.Mode(), ModeName)
	}

	provider, ok := backend.(duckengine.SandboxPolicyProvider)
	if !ok {
		t.Fatal("expected TemplateBackend to implement SandboxPolicyProvider")
	}
	policy := provider.SandboxPolicy()
	if !policy.NeedsExternalAccess || len(policy.AllowedDirs) != 1 || policy.AllowedDirs[0] != baseDir {
		t.Fatalf("unexpected sandbox policy: %+v", policy)
	}

	eng := duckengine.NewWithOptions(duckengine.Options{
		QueryTimeout: 10 * time.Second,
		Storage:      backend,
	})
	defer func() { _ = eng.Close() }()

	ctx := context.Background()
	sc := duckengine.SessionContext{WorkspaceID: 7}

	if _, err := eng.ExecuteSQL(ctx, `CREATE TABLE items (id INTEGER, label VARCHAR)`, sc, 10); err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}
	if _, err := eng.ExecuteSQL(ctx, `INSERT INTO items VALUES (1, 'alpha'), (2, 'beta')`, sc, 10); err != nil {
		t.Fatalf("INSERT failed: %v", err)
	}

	res, err := eng.ExecuteSQL(ctx, `SELECT COUNT(*) FROM items`, sc, 10)
	if err != nil {
		t.Fatalf("SELECT COUNT(*) failed: %v", err)
	}
	if res.RowCount != 1 || res.Rows[0][0] != int64(2) {
		t.Fatalf("expected count=2, got %+v", res.Rows)
	}

	stats, err := eng.StorageStats(7)
	if err != nil {
		t.Fatalf("StorageStats failed: %v", err)
	}
	if stats.Mode != ModeName || stats.UsedBytes <= 0 || !strings.HasPrefix(stats.Location, "template://") {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	if _, err := eng.CompactWorkspace(ctx, 7); err == nil {
		t.Fatal("expected CompactWorkspace to report unsupported")
	}

	resetStats, err := eng.ResetWorkspace(ctx, 7)
	if err != nil {
		t.Fatalf("ResetWorkspace failed: %v", err)
	}
	if resetStats.UsedBytes != 0 {
		t.Fatalf("expected UsedBytes=0 after reset, got %d", resetStats.UsedBytes)
	}

	if err := eng.DeleteWorkspaceStorage(7); err != nil {
		t.Fatalf("DeleteWorkspaceStorage failed: %v", err)
	}
}

func TestTemplateConnectorEnvParserDirect(t *testing.T) {
	// Smoke-test config.NewEnv compatibility with the parser keys.
	env := config.NewEnv(map[string]string{
		"TEMPLATE_BASE_DIR":        t.TempDir(),
		"TEMPLATE_READ_ONLY":       "true",
		"TEMPLATE_EXTERNAL_ACCESS": "true",
	})
	cfg := duckengine.StorageConfig{Mode: ModeName}
	if cfg.Extra == nil {
		cfg.Extra = map[string]any{}
	}
	cfg.Extra[extraKeyBaseDir] = env.String("TEMPLATE_BASE_DIR", "")
	cfg.Extra[extraKeyReadOnly] = env.Bool("TEMPLATE_READ_ONLY", false)
	cfg.Extra[extraKeyExternalOK] = env.Bool("TEMPLATE_EXTERNAL_ACCESS", false)

	b, err := New(cfg)
	if err != nil {
		t.Fatalf("New(cfg) failed: %v", err)
	}
	if err := b.Validate(); err != nil {
		t.Fatalf("Validate() failed: %v", err)
	}
	if _, err := b.Reset(context.Background(), 1); err == nil {
		t.Fatal("expected Reset to fail in read-only mode")
	}
}
