// Package connector demonstrates a minimal, self-contained DuckLens storage
// connector implementing duckengine.StorageBackend and
// duckengine.SandboxPolicyProvider with zero external dependencies.
package connector

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"go.laravel.com/config"

	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/services"
)

// ModeName is the storage mode identifier selected via DUCKLENS_STORAGE_MODE.
const ModeName = "template"

const (
	extraKeyBaseDir    = "template_base_dir"
	extraKeyReadOnly   = "template_read_only"
	extraKeyExternalOK = "template_external_access"
)

// Config holds connector-specific settings parsed from StorageConfig.Extra.
type Config struct {
	BaseDir             string
	ReadOnly            bool
	NeedsExternalAccess bool
}

// TemplateBackend attaches a per-workspace DuckDB database file under BaseDir.
// Replace the SQL inside Attach with your own DuckDB extension/ATTACH logic
// (for example: PostgreSQL, MySQL, BigQuery, or MotherDuck).
type TemplateBackend struct {
	cfg Config

	mu      sync.Mutex
	wsLocks map[int64]*sync.Mutex
}

var (
	_ duckengine.StorageBackend        = (*TemplateBackend)(nil)
	_ duckengine.SandboxPolicyProvider = (*TemplateBackend)(nil)
)

// Register registers the "template" storage backend mode with duckengine.
// Call this during startup before laravel.New(bootstrap.Options(...)).
func Register() {
	duckengine.RegisterStorageBackend(ModeName, New)
}

// RegisterEnvParser registers optional env-var parsing and validation for
// DUCKLENS_STORAGE_MODE=template.
func RegisterEnvParser() {
	services.RegisterStorageEnvParser(ModeName, func(env *config.Env, cfg *duckengine.StorageConfig) {
		if cfg.Extra == nil {
			cfg.Extra = map[string]any{}
		}
		if dir := strings.TrimSpace(env.String("TEMPLATE_BASE_DIR", "")); dir != "" {
			cfg.Extra[extraKeyBaseDir] = dir
		}
		cfg.Extra[extraKeyReadOnly] = env.Bool("TEMPLATE_READ_ONLY", false)
		cfg.Extra[extraKeyExternalOK] = env.Bool("TEMPLATE_EXTERNAL_ACCESS", false)
	})
}

// New constructs a TemplateBackend from a duckengine.StorageConfig.
func New(sc duckengine.StorageConfig) (duckengine.StorageBackend, error) {
	baseDir := strings.TrimSpace(sc.DataDir)
	readOnly := false
	externalAccess := false

	if sc.Extra != nil {
		if v, ok := sc.Extra[extraKeyBaseDir].(string); ok && strings.TrimSpace(v) != "" {
			baseDir = strings.TrimSpace(v)
		}
		if v, ok := sc.Extra[extraKeyReadOnly].(bool); ok {
			readOnly = v
		}
		if v, ok := sc.Extra[extraKeyExternalOK].(bool); ok {
			externalAccess = v
		}
	}

	if baseDir == "" {
		baseDir = filepath.Join(os.TempDir(), "ducklens-template-connector")
	}
	if abs, err := filepath.Abs(baseDir); err == nil {
		baseDir = abs
	}

	return &TemplateBackend{
		cfg: Config{
			BaseDir:             baseDir,
			ReadOnly:            readOnly,
			NeedsExternalAccess: externalAccess,
		},
		wsLocks: make(map[int64]*sync.Mutex),
	}, nil
}

// Mode returns the canonical storage mode identifier.
func (b *TemplateBackend) Mode() string { return ModeName }

// SandboxPolicy declares filesystem and external-access requirements when
// DuckDB session sandboxing is active.
func (b *TemplateBackend) SandboxPolicy() duckengine.StorageSandboxPolicy {
	return duckengine.StorageSandboxPolicy{
		AllowedDirs:         []string{b.cfg.BaseDir},
		NeedsExternalAccess: b.cfg.NeedsExternalAccess,
	}
}

// Validate verifies the backend configuration before accepting queries.
func (b *TemplateBackend) Validate() error {
	if strings.TrimSpace(b.cfg.BaseDir) == "" {
		return fmt.Errorf("template connector requires a non-empty base directory")
	}
	if err := os.MkdirAll(b.cfg.BaseDir, 0o755); err != nil {
		return fmt.Errorf("template connector creating base dir %q: %w", b.cfg.BaseDir, err)
	}
	return nil
}

// PrepareSession acquires a per-workspace mutex for the lifetime of a DuckDB session.
func (b *TemplateBackend) PrepareSession(workspaceID int64) (func(), error) {
	if workspaceID <= 0 {
		return func() {}, nil
	}
	lock := b.workspaceLock(workspaceID)
	lock.Lock()
	return lock.Unlock, nil
}

// Attach mounts the workspace catalog onto conn and selects it as active.
func (b *TemplateBackend) Attach(ctx context.Context, conn *sql.Conn, _ *duckengine.Engine, workspaceID int64) error {
	if workspaceID <= 0 {
		return nil
	}
	if err := os.MkdirAll(b.cfg.BaseDir, 0o755); err != nil {
		return fmt.Errorf("template connector ensuring base dir: %w", err)
	}

	dbPath := b.workspaceDBPath(workspaceID)
	attachSQL := fmt.Sprintf("ATTACH %s AS ws", quoteSQLString(dbPath))
	if b.cfg.ReadOnly {
		attachSQL += " (READ_ONLY)"
	}

	if _, err := conn.ExecContext(ctx, attachSQL); err != nil {
		return fmt.Errorf("template connector attaching workspace %d: %w", workspaceID, err)
	}
	if _, err := conn.ExecContext(ctx, "USE ws"); err != nil {
		return fmt.Errorf("template connector selecting workspace %d: %w", workspaceID, err)
	}
	return nil
}

// Stats returns usage metadata for the given workspace.
func (b *TemplateBackend) Stats(workspaceID int64) (duckengine.StorageStats, error) {
	var used int64
	loc := ""
	if workspaceID > 0 {
		p := b.workspaceDBPath(workspaceID)
		loc = "template://" + filepath.Base(p)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			used = info.Size()
		}
	}
	return duckengine.StorageStats{
		Mode:        ModeName,
		WorkspaceID: workspaceID,
		UsedBytes:   used,
		CanCompact:  false,
		CanReset:    workspaceID > 0 && !b.cfg.ReadOnly,
		Location:    loc,
	}, nil
}

// Compact is not supported in this minimal example connector.
func (b *TemplateBackend) Compact(_ context.Context, _ *duckengine.Engine, _ int64) (duckengine.StorageStats, error) {
	return duckengine.StorageStats{}, fmt.Errorf("compact is not supported by %s connector", ModeName)
}

// Reset removes the workspace database file when writable.
func (b *TemplateBackend) Reset(_ context.Context, workspaceID int64) (duckengine.StorageStats, error) {
	if b.cfg.ReadOnly {
		return duckengine.StorageStats{}, fmt.Errorf("reset is disabled in read-only mode")
	}
	if workspaceID <= 0 {
		return b.Stats(workspaceID)
	}
	lock := b.workspaceLock(workspaceID)
	lock.Lock()
	defer lock.Unlock()

	if err := os.Remove(b.workspaceDBPath(workspaceID)); err != nil && !os.IsNotExist(err) {
		return duckengine.StorageStats{}, fmt.Errorf("template connector reset workspace %d: %w", workspaceID, err)
	}
	return b.Stats(workspaceID)
}

// DeleteWorkspace removes persistent files associated with a deleted workspace.
func (b *TemplateBackend) DeleteWorkspace(workspaceID int64) error {
	if workspaceID <= 0 {
		return nil
	}
	lock := b.workspaceLock(workspaceID)
	lock.Lock()
	defer lock.Unlock()

	if err := os.Remove(b.workspaceDBPath(workspaceID)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("template connector delete workspace %d: %w", workspaceID, err)
	}
	return nil
}

func (b *TemplateBackend) workspaceDBPath(workspaceID int64) string {
	return filepath.Join(b.cfg.BaseDir, fmt.Sprintf("template_ws_%d.duckdb", workspaceID))
}

func (b *TemplateBackend) workspaceLock(workspaceID int64) *sync.Mutex {
	b.mu.Lock()
	defer b.mu.Unlock()
	l, ok := b.wsLocks[workspaceID]
	if !ok {
		l = &sync.Mutex{}
		b.wsLocks[workspaceID] = l
	}
	return l
}

func quoteSQLString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
