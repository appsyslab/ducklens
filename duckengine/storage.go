package duckengine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

const (
	StorageModeLocal  = "local"
	StorageModeMemory = "memory"
)

const (
	DefaultMaxTempDirSize = "2GB"
	DefaultMaxWorkspaceMB = int64(1024)
	DefaultMinFreeDiskMB  = int64(512)
)

// StorageConfig configures the pluggable DuckDB storage backend.
// External packages (such as ducklens-cloud) can pass backend-specific settings via Extra.
type StorageConfig struct {
	Mode           string
	DataDir        string
	MaxTempDirSize string
	MaxWorkspaceMB int64
	MinFreeDiskMB  int64
	Extra          map[string]any
}

// StorageStats reports workspace storage usage, limits, and available maintenance actions.
type StorageStats struct {
	Mode             string `json:"mode"`
	WorkspaceID      int64  `json:"workspace_id"`
	UsedBytes        int64  `json:"used_bytes"`
	QuotaBytes       int64  `json:"quota_bytes"`
	FreeDiskBytes    int64  `json:"free_disk_bytes"`
	MinFreeDiskBytes int64  `json:"min_free_disk_bytes"`
	CanCompact       bool   `json:"can_compact"`
	CanReset         bool   `json:"can_reset"`
	Location         string `json:"location"`
}

// StorageSandboxPolicy declares filesystem and external-access requirements
// for a StorageBackend when DuckDB session sandboxing is enabled.
type StorageSandboxPolicy struct {
	AllowedDirs         []string
	NeedsExternalAccess bool
}

// SandboxPolicyProvider is an optional interface that StorageBackend
// implementations may satisfy to declare directories or external access
// required during sandboxed DuckDB sessions.
type SandboxPolicyProvider interface {
	SandboxPolicy() StorageSandboxPolicy
}

// StorageBackend abstracts how per-workspace DuckDB catalogs are attached,
// protected against disk exhaustion, inspected, compacted, and reset.
type StorageBackend interface {
	Mode() string
	Validate() error
	// PrepareSession checks quotas and acquires any per-workspace lock needed
	// for the lifetime of a DuckDB session. Callers MUST invoke the returned
	// release func after closing the session.
	PrepareSession(workspaceID int64) (release func(), err error)
	// Attach attaches the workspace catalog/database onto an open DuckDB session
	// and switches the active catalog to it.
	Attach(ctx context.Context, conn *sql.Conn, e *Engine, workspaceID int64) error
	// Stats returns current storage usage and guardrails for a workspace.
	Stats(workspaceID int64) (StorageStats, error)
	// Compact reclaims unused space (CHECKPOINT / VACUUM) when supported.
	Compact(ctx context.Context, e *Engine, workspaceID int64) (StorageStats, error)
	// Reset clears the persistent workspace database when supported.
	Reset(ctx context.Context, workspaceID int64) (StorageStats, error)
	// DeleteWorkspace removes persistent storage associated with a deleted workspace.
	DeleteWorkspace(workspaceID int64) error
}

// StorageBackendFactory constructs a StorageBackend for a registered mode.
type StorageBackendFactory func(cfg StorageConfig) (StorageBackend, error)

var (
	registryMu       sync.RWMutex
	storageFactories = map[string]StorageBackendFactory{
		StorageModeLocal: func(cfg StorageConfig) (StorageBackend, error) {
			return newLocalStorageBackend(cfg), nil
		},
		StorageModeMemory: func(_ StorageConfig) (StorageBackend, error) {
			return &MemoryStorageBackend{}, nil
		},
	}
)

// RegisterStorageBackend registers a custom storage backend mode (for example,
// "ducklake" in ducklens-cloud). Safe to call during startup/init.
func RegisterStorageBackend(mode string, factory StorageBackendFactory) {
	key := strings.ToLower(strings.TrimSpace(mode))
	if key == "" || factory == nil {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	storageFactories[key] = factory
}

// RegisteredStorageModes returns the sorted list of available storage modes.
func RegisteredStorageModes() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	modes := make([]string, 0, len(storageFactories))
	for k := range storageFactories {
		modes = append(modes, k)
	}
	sort.Strings(modes)
	return modes
}

// NormalizeStorageMode normalizes and validates a storage mode string against
// all built-in and registered backends.
func NormalizeStorageMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode == "" {
		return StorageModeLocal, nil
	}
	registryMu.RLock()
	_, ok := storageFactories[mode]
	registryMu.RUnlock()
	if !ok {
		return "", fmt.Errorf("invalid DUCKLENS_STORAGE_MODE %q (expected one of: %s)", raw, strings.Join(RegisteredStorageModes(), ", "))
	}
	return mode, nil
}

// NewStorageBackend builds and validates the configured StorageBackend.
func NewStorageBackend(cfg StorageConfig) (StorageBackend, error) {
	mode, err := NormalizeStorageMode(cfg.Mode)
	if err != nil {
		return nil, err
	}
	cfg.Mode = mode

	registryMu.RLock()
	factory := storageFactories[mode]
	registryMu.RUnlock()

	backend, err := factory(cfg)
	if err != nil {
		return nil, err
	}
	if err := backend.Validate(); err != nil {
		return nil, err
	}
	return backend, nil
}

// ---------------------------------------------------------------------------
// Local Storage Backend (`ws_<id>.duckdb` on local disk / volume)
// ---------------------------------------------------------------------------

type LocalStorageBackend struct {
	dataDir          string
	quotaBytes       int64
	minFreeDiskBytes int64

	mu      sync.Mutex
	wsLocks map[int64]*sync.Mutex
}

func newLocalStorageBackend(cfg StorageConfig) *LocalStorageBackend {
	dir := strings.TrimSpace(cfg.DataDir)
	if dir == "" {
		dir = filepath.Join("storage", "app", "private", "workspaces")
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}

	var quotaBytes int64
	if cfg.MaxWorkspaceMB > 0 {
		quotaBytes = cfg.MaxWorkspaceMB * 1024 * 1024
	}
	var minFreeDiskBytes int64
	if cfg.MinFreeDiskMB > 0 {
		minFreeDiskBytes = cfg.MinFreeDiskMB * 1024 * 1024
	}

	return &LocalStorageBackend{
		dataDir:          dir,
		quotaBytes:       quotaBytes,
		minFreeDiskBytes: minFreeDiskBytes,
		wsLocks:          make(map[int64]*sync.Mutex),
	}
}

func (b *LocalStorageBackend) Mode() string { return StorageModeLocal }

func (b *LocalStorageBackend) SandboxPolicy() StorageSandboxPolicy {
	if strings.TrimSpace(b.dataDir) == "" {
		return StorageSandboxPolicy{}
	}
	return StorageSandboxPolicy{
		AllowedDirs:         []string{b.dataDir},
		NeedsExternalAccess: false,
	}
}

func (b *LocalStorageBackend) Validate() error {
	if err := os.MkdirAll(b.dataDir, 0o755); err != nil {
		return fmt.Errorf("creating local workspace storage directory %q: %w", b.dataDir, err)
	}
	return nil
}

func (b *LocalStorageBackend) workspaceLock(workspaceID int64) *sync.Mutex {
	b.mu.Lock()
	defer b.mu.Unlock()
	l, ok := b.wsLocks[workspaceID]
	if !ok {
		l = &sync.Mutex{}
		b.wsLocks[workspaceID] = l
	}
	return l
}

func (b *LocalStorageBackend) workspacePath(workspaceID int64) string {
	return filepath.Join(b.dataDir, fmt.Sprintf("ws_%d.duckdb", workspaceID))
}

func (b *LocalStorageBackend) workspaceUsedBytes(workspaceID int64) int64 {
	if workspaceID <= 0 {
		return 0
	}
	base := b.workspacePath(workspaceID)
	var total int64
	for _, p := range []string{base, base + ".wal"} {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			total += info.Size()
		}
	}
	return total
}

func (b *LocalStorageBackend) checkGuardrails(workspaceID int64) error {
	if workspaceID <= 0 {
		return nil
	}
	if b.quotaBytes > 0 {
		used := b.workspaceUsedBytes(workspaceID)
		if used >= b.quotaBytes {
			return fmt.Errorf(
				"workspace storage quota exceeded (%s used / %s limit); compact or reset workspace storage to free space",
				formatBytes(used), formatBytes(b.quotaBytes),
			)
		}
	}
	if b.minFreeDiskBytes > 0 {
		freeBytes, err := availableDiskBytes(b.dataDir)
		if err == nil && freeBytes > 0 && freeBytes < b.minFreeDiskBytes {
			return fmt.Errorf(
				"insufficient free disk space on storage volume (%s available, minimum floor %s); free disk space or reset unused workspaces",
				formatBytes(freeBytes), formatBytes(b.minFreeDiskBytes),
			)
		}
	}
	return nil
}

func (b *LocalStorageBackend) PrepareSession(workspaceID int64) (func(), error) {
	if workspaceID <= 0 {
		return func() {}, nil
	}
	lock := b.workspaceLock(workspaceID)
	lock.Lock()
	if err := b.checkGuardrails(workspaceID); err != nil {
		lock.Unlock()
		return nil, err
	}
	return lock.Unlock, nil
}

func (b *LocalStorageBackend) Attach(ctx context.Context, conn *sql.Conn, _ *Engine, workspaceID int64) error {
	if workspaceID <= 0 {
		return nil
	}
	if err := os.MkdirAll(b.dataDir, 0o755); err != nil {
		return fmt.Errorf("ensuring workspace storage dir: %w", err)
	}
	dbPath := b.workspacePath(workspaceID)
	if _, err := conn.ExecContext(ctx, fmt.Sprintf("ATTACH %s AS ws", quoteLiteral(dbPath))); err != nil {
		return fmt.Errorf("attaching local workspace database: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "USE ws"); err != nil {
		return fmt.Errorf("selecting local workspace database: %w", err)
	}
	return nil
}

func (b *LocalStorageBackend) Stats(workspaceID int64) (StorageStats, error) {
	freeBytes, _ := availableDiskBytes(b.dataDir)
	loc := ""
	if workspaceID > 0 {
		loc = filepath.Base(b.workspacePath(workspaceID))
	}
	return StorageStats{
		Mode:             StorageModeLocal,
		WorkspaceID:      workspaceID,
		UsedBytes:        b.workspaceUsedBytes(workspaceID),
		QuotaBytes:       b.quotaBytes,
		FreeDiskBytes:    freeBytes,
		MinFreeDiskBytes: b.minFreeDiskBytes,
		CanCompact:       workspaceID > 0,
		CanReset:         workspaceID > 0,
		Location:         loc,
	}, nil
}

func (b *LocalStorageBackend) Compact(ctx context.Context, e *Engine, workspaceID int64) (StorageStats, error) {
	if workspaceID <= 0 {
		return b.Stats(workspaceID)
	}
	lock := b.workspaceLock(workspaceID)
	lock.Lock()
	defer lock.Unlock()

	dbPath := b.workspacePath(workspaceID)
	if _, err := os.Stat(dbPath); errors.Is(err, os.ErrNotExist) {
		return b.Stats(workspaceID)
	}

	db, err := sql.Open("duckdb", "")
	if err != nil {
		return StorageStats{}, fmt.Errorf("opening duckdb for compact: %w", err)
	}
	defer db.Close()

	conn, err := db.Conn(ctx)
	if err != nil {
		return StorageStats{}, fmt.Errorf("acquiring duckdb connection for compact: %w", err)
	}
	defer conn.Close()

	e.applyResourceGuardrails(ctx, conn)

	if _, err := conn.ExecContext(ctx, fmt.Sprintf("ATTACH %s AS ws", quoteLiteral(dbPath))); err != nil {
		return StorageStats{}, fmt.Errorf("attaching workspace for compact: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "USE ws"); err != nil {
		return StorageStats{}, fmt.Errorf("selecting workspace for compact: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "FORCE CHECKPOINT ws"); err != nil {
		// Fall back to standard CHECKPOINT if FORCE CHECKPOINT is unavailable.
		if _, err2 := conn.ExecContext(ctx, "CHECKPOINT"); err2 != nil {
			return StorageStats{}, fmt.Errorf("checkpointing workspace: %w", err2)
		}
	}
	_, _ = conn.ExecContext(ctx, "VACUUM")
	_, _ = conn.ExecContext(ctx, "USE memory")
	_, _ = conn.ExecContext(ctx, "DETACH ws")

	return b.Stats(workspaceID)
}

func (b *LocalStorageBackend) Reset(_ context.Context, workspaceID int64) (StorageStats, error) {
	if workspaceID <= 0 {
		return b.Stats(workspaceID)
	}
	lock := b.workspaceLock(workspaceID)
	lock.Lock()
	defer lock.Unlock()

	if err := b.removeWorkspaceFilesLocked(workspaceID); err != nil {
		return StorageStats{}, err
	}
	return b.Stats(workspaceID)
}

func (b *LocalStorageBackend) DeleteWorkspace(workspaceID int64) error {
	if workspaceID <= 0 {
		return nil
	}
	lock := b.workspaceLock(workspaceID)
	lock.Lock()
	defer lock.Unlock()
	return b.removeWorkspaceFilesLocked(workspaceID)
}

func (b *LocalStorageBackend) removeWorkspaceFilesLocked(workspaceID int64) error {
	base := b.workspacePath(workspaceID)
	for _, p := range []string{base, base + ".wal", base + ".tmp"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("removing workspace storage file %q: %w", filepath.Base(p), err)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Memory Storage Backend (in-memory only, spill-only temp dir)
// ---------------------------------------------------------------------------

type MemoryStorageBackend struct{}

func (b *MemoryStorageBackend) Mode() string    { return StorageModeMemory }
func (b *MemoryStorageBackend) Validate() error { return nil }
func (b *MemoryStorageBackend) PrepareSession(_ int64) (func(), error) {
	return func() {}, nil
}
func (b *MemoryStorageBackend) Attach(_ context.Context, _ *sql.Conn, _ *Engine, _ int64) error {
	return nil
}
func (b *MemoryStorageBackend) Stats(workspaceID int64) (StorageStats, error) {
	return StorageStats{
		Mode:        StorageModeMemory,
		WorkspaceID: workspaceID,
		CanCompact:  false,
		CanReset:    false,
		Location:    ":memory:",
	}, nil
}
func (b *MemoryStorageBackend) Compact(_ context.Context, _ *Engine, _ int64) (StorageStats, error) {
	return StorageStats{}, fmt.Errorf("compact is only available in local storage mode")
}
func (b *MemoryStorageBackend) Reset(_ context.Context, _ int64) (StorageStats, error) {
	return StorageStats{}, fmt.Errorf("reset is only available in local storage mode")
}
func (b *MemoryStorageBackend) DeleteWorkspace(_ int64) error { return nil }

func formatBytes(n int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.2f GB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
