package duckengine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	StorageModeLocal    = "local"
	StorageModeDuckLake = "ducklake"
	StorageModeMemory   = "memory"
)

const (
	DefaultMaxTempDirSize = "2GB"
	DefaultMaxWorkspaceMB = int64(1024)
	DefaultMinFreeDiskMB  = int64(512)
)

// StorageConfig configures the pluggable DuckDB storage backend.
type StorageConfig struct {
	Mode               string
	DataDir            string
	MaxTempDirSize     string
	MaxWorkspaceMB     int64
	MinFreeDiskMB      int64
	DuckLakeCatalogURL string
	DuckLakeDataPath   string
	DuckLakeS3Region   string
	DuckLakeS3Endpoint string
	DuckLakeS3URLStyle string
	DuckLakeS3KeyID    string
	DuckLakeS3Secret   string
	DuckLakeS3UseSSL   *bool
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

// NormalizeStorageMode normalizes and validates a storage mode string.
func NormalizeStorageMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode == "" {
		return StorageModeLocal, nil
	}
	switch mode {
	case StorageModeLocal, StorageModeDuckLake, StorageModeMemory:
		return mode, nil
	default:
		return "", fmt.Errorf("invalid DUCKLENS_STORAGE_MODE %q (expected one of: local, ducklake, memory)", raw)
	}
}

// NewStorageBackend builds and validates the configured StorageBackend.
func NewStorageBackend(cfg StorageConfig) (StorageBackend, error) {
	mode, err := NormalizeStorageMode(cfg.Mode)
	if err != nil {
		return nil, err
	}
	cfg.Mode = mode

	var backend StorageBackend
	switch mode {
	case StorageModeLocal:
		backend = newLocalStorageBackend(cfg)
	case StorageModeDuckLake:
		backend = newDuckLakeStorageBackend(cfg)
	case StorageModeMemory:
		backend = &MemoryStorageBackend{}
	default:
		return nil, fmt.Errorf("unsupported storage mode %q", mode)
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
// DuckLake Storage Backend (Metadata in Postgres/SQLite + Parquet in s3://)
// ---------------------------------------------------------------------------

type DuckLakeStorageBackend struct {
	catalogURL string
	dataPath   string
	s3Region   string
	s3Endpoint string
	s3URLStyle string
	s3KeyID    string
	s3Secret   string
	s3UseSSL   *bool
}

func newDuckLakeStorageBackend(cfg StorageConfig) *DuckLakeStorageBackend {
	return &DuckLakeStorageBackend{
		catalogURL: strings.TrimSpace(cfg.DuckLakeCatalogURL),
		dataPath:   strings.TrimRight(strings.TrimSpace(cfg.DuckLakeDataPath), "/"),
		s3Region:   strings.TrimSpace(cfg.DuckLakeS3Region),
		s3Endpoint: strings.TrimSpace(cfg.DuckLakeS3Endpoint),
		s3URLStyle: strings.TrimSpace(cfg.DuckLakeS3URLStyle),
		s3KeyID:    strings.TrimSpace(cfg.DuckLakeS3KeyID),
		s3Secret:   strings.TrimSpace(cfg.DuckLakeS3Secret),
		s3UseSSL:   cfg.DuckLakeS3UseSSL,
	}
}

func (b *DuckLakeStorageBackend) Mode() string { return StorageModeDuckLake }

func (b *DuckLakeStorageBackend) Validate() error {
	var problems []string

	if b.dataPath == "" {
		problems = append(problems, "DUCKLAKE_DATA_PATH is required when DUCKLENS_STORAGE_MODE=ducklake (e.g. s3://my-bucket/ducklens)")
	} else {
		lower := strings.ToLower(b.dataPath)
		if !strings.HasPrefix(lower, "s3://") && !strings.HasPrefix(lower, "gs://") && !strings.HasPrefix(lower, "az://") && !strings.HasPrefix(lower, "r2://") {
			problems = append(problems, fmt.Sprintf("DUCKLAKE_DATA_PATH must be an object-store URI such as s3://bucket/prefix (got %q)", b.dataPath))
		}
	}

	if b.catalogURL == "" {
		problems = append(problems, "DUCKLAKE_CATALOG_URL (or a Postgres/SQLite DATABASE_URL) is required when DUCKLENS_STORAGE_MODE=ducklake")
	} else if _, err := duckLakeCatalogDSN(b.catalogURL); err != nil {
		problems = append(problems, err.Error())
	}

	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func (b *DuckLakeStorageBackend) PrepareSession(_ int64) (func(), error) {
	return func() {}, nil
}

func (b *DuckLakeStorageBackend) Attach(ctx context.Context, conn *sql.Conn, e *Engine, workspaceID int64) error {
	if workspaceID <= 0 {
		return nil
	}

	if err := e.ensureExtension(ctx, conn, "httpfs"); err != nil {
		return fmt.Errorf("loading DuckDB httpfs extension for DuckLake: %w", err)
	}
	if err := e.ensureExtension(ctx, conn, "ducklake"); err != nil {
		return fmt.Errorf("loading DuckDB ducklake extension: %w", err)
	}

	catalogDSN, err := duckLakeCatalogDSN(b.catalogURL)
	if err != nil {
		return err
	}
	if strings.HasPrefix(catalogDSN, "postgres:") {
		if err := e.ensureExtension(ctx, conn, "postgres"); err != nil {
			return fmt.Errorf("loading DuckDB postgres extension for DuckLake catalog: %w", err)
		}
	} else if strings.HasPrefix(catalogDSN, "sqlite:") {
		if err := e.ensureExtension(ctx, conn, "sqlite"); err != nil {
			return fmt.Errorf("loading DuckDB sqlite extension for DuckLake catalog: %w", err)
		}
	}

	if err := b.applyDuckLakeS3Secret(ctx, conn); err != nil {
		return fmt.Errorf("configuring DuckLake S3 credentials: %w", err)
	}

	wsDataPath := fmt.Sprintf("%s/ws_%d", b.dataPath, workspaceID)
	wsSchema := fmt.Sprintf("ducklens_ws_%d", workspaceID)
	attachStmt := fmt.Sprintf(
		"ATTACH %s AS ws (DATA_PATH %s, METADATA_SCHEMA %s)",
		quoteLiteral("ducklake:"+catalogDSN),
		quoteLiteral(wsDataPath),
		quoteLiteral(wsSchema),
	)
	if _, err := conn.ExecContext(ctx, attachStmt); err != nil {
		return fmt.Errorf("attaching DuckLake workspace catalog: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "USE ws"); err != nil {
		return fmt.Errorf("selecting DuckLake workspace catalog: %w", err)
	}
	return nil
}

func (b *DuckLakeStorageBackend) applyDuckLakeS3Secret(ctx context.Context, conn *sql.Conn) error {
	if b.s3KeyID == "" && b.s3Endpoint == "" && b.s3Region == "" {
		return nil
	}
	parts := []string{"TYPE s3"}
	if b.s3KeyID != "" {
		parts = append(parts, fmt.Sprintf("KEY_ID %s", quoteLiteral(b.s3KeyID)))
		parts = append(parts, fmt.Sprintf("SECRET %s", quoteLiteral(b.s3Secret)))
	} else {
		parts = append(parts, "PROVIDER credential_chain")
	}
	if b.s3Region != "" {
		parts = append(parts, fmt.Sprintf("REGION %s", quoteLiteral(b.s3Region)))
	}
	if b.s3Endpoint != "" {
		parts = append(parts, fmt.Sprintf("ENDPOINT %s", quoteLiteral(b.s3Endpoint)))
	}
	if b.s3URLStyle == "path" || b.s3URLStyle == "vhost" {
		parts = append(parts, fmt.Sprintf("URL_STYLE %s", quoteLiteral(b.s3URLStyle)))
	}
	if b.s3UseSSL != nil {
		parts = append(parts, fmt.Sprintf("USE_SSL %t", *b.s3UseSSL))
	}
	stmt := fmt.Sprintf("CREATE OR REPLACE SECRET _ducklens_ducklake_s3 (%s)", strings.Join(parts, ", "))
	_, err := conn.ExecContext(ctx, stmt)
	return err
}

func (b *DuckLakeStorageBackend) Stats(workspaceID int64) (StorageStats, error) {
	loc := b.dataPath
	if workspaceID > 0 {
		loc = fmt.Sprintf("%s/ws_%d", b.dataPath, workspaceID)
	}
	return StorageStats{
		Mode:        StorageModeDuckLake,
		WorkspaceID: workspaceID,
		CanCompact:  false,
		CanReset:    false,
		Location:    loc,
	}, nil
}

func (b *DuckLakeStorageBackend) Compact(_ context.Context, _ *Engine, workspaceID int64) (StorageStats, error) {
	return StorageStats{}, fmt.Errorf("compact is not supported in %s mode (tables are stored as Parquet in object storage)", StorageModeDuckLake)
}

func (b *DuckLakeStorageBackend) Reset(_ context.Context, _ int64) (StorageStats, error) {
	return StorageStats{}, fmt.Errorf("reset is not supported in %s mode", StorageModeDuckLake)
}

func (b *DuckLakeStorageBackend) DeleteWorkspace(_ int64) error {
	return nil
}

// duckLakeCatalogDSN normalizes DATABASE_URL / DUCKLAKE_CATALOG_URL into a
// DuckLake metadata specifier (postgres:... or sqlite:...).
func duckLakeCatalogDSN(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("DUCKLAKE_CATALOG_URL is empty")
	}
	lower := strings.ToLower(s)
	switch {
	case strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://"):
		u, err := url.Parse(s)
		if err != nil {
			return "", fmt.Errorf("invalid Postgres catalog URL: %w", err)
		}
		if u.Host == "" {
			return "", errors.New("invalid Postgres catalog URL: missing host")
		}
		return "postgres:" + s, nil
	case strings.HasPrefix(lower, "postgres:"):
		return s, nil
	case strings.HasPrefix(lower, "sqlite:"):
		path := strings.TrimPrefix(s, "sqlite:")
		if path == "" || path == ":memory:" {
			return "", errors.New("DUCKLAKE_CATALOG_URL cannot use an in-memory SQLite database; provide a PostgreSQL URL or file-backed SQLite path")
		}
		return "sqlite:" + path, nil
	default:
		return "", fmt.Errorf("unsupported DUCKLENS DuckLake catalog URL scheme in %q (expected postgres://, postgresql://, or sqlite:)", s)
	}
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
