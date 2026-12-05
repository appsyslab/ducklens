package duckengine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLocalStoragePersistenceCompactAndReset(t *testing.T) {
	dir := t.TempDir()
	backend, err := NewStorageBackend(StorageConfig{
		Mode:           StorageModeLocal,
		DataDir:        dir,
		MaxWorkspaceMB: 64,
		MinFreeDiskMB:  1,
	})
	if err != nil {
		t.Fatalf("NewStorageBackend(local) failed: %v", err)
	}

	eng := NewWithOptions(Options{
		QueryTimeout:   15 * time.Second,
		MemoryLimit:    "512MB",
		TempDir:        filepath.Join(dir, "tmp"),
		MaxTempDirSize: "256MB",
		Storage:        backend,
	})

	ctx := context.Background()
	sc := SessionContext{WorkspaceID: 42}

	// Create a persistent table in workspace 42.
	if _, err := eng.ExecuteSQL(ctx, `CREATE TABLE notes (id INTEGER, body VARCHAR)`, sc, 100); err != nil {
		t.Fatalf("CREATE TABLE failed: %v", err)
	}
	if _, err := eng.ExecuteSQL(ctx, `INSERT INTO notes VALUES (1, 'hello'), (2, 'ducklens')`, sc, 100); err != nil {
		t.Fatalf("INSERT failed: %v", err)
	}

	// Query from a brand-new session to confirm persistence.
	res, err := eng.ExecuteSQL(ctx, `SELECT count(*) AS cnt FROM notes`, sc, 100)
	if err != nil {
		t.Fatalf("SELECT persisted table failed: %v", err)
	}
	if res.RowCount != 1 || res.Rows[0][0] != int64(2) {
		t.Fatalf("expected count=2, got %+v", res.Rows)
	}

	// Verify workspace isolation: workspace 99 should not see workspace 42's table.
	if _, err := eng.ExecuteSQL(ctx, `SELECT * FROM notes`, SessionContext{WorkspaceID: 99}, 100); err == nil {
		t.Fatal("expected workspace 99 to not see workspace 42's table")
	}

	// Verify Stats reports non-zero usage and local capabilities.
	stats, err := eng.StorageStats(42)
	if err != nil {
		t.Fatalf("StorageStats failed: %v", err)
	}
	if stats.Mode != StorageModeLocal || !stats.CanCompact || !stats.CanReset {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if stats.UsedBytes <= 0 {
		t.Fatalf("expected UsedBytes > 0, got %d", stats.UsedBytes)
	}

	// Verify Compact succeeds and preserves data.
	compacted, err := eng.CompactWorkspace(ctx, 42)
	if err != nil {
		t.Fatalf("CompactWorkspace failed: %v", err)
	}
	if compacted.Mode != StorageModeLocal {
		t.Fatalf("unexpected compacted stats: %+v", compacted)
	}

	resAfterCompact, err := eng.ExecuteSQL(ctx, `SELECT count(*) FROM notes`, sc, 100)
	if err != nil || resAfterCompact.Rows[0][0] != int64(2) {
		t.Fatalf("expected data preserved after compact, got res=%+v err=%v", resAfterCompact, err)
	}

	// Verify Reset clears the workspace DB file.
	resetStats, err := eng.ResetWorkspace(ctx, 42)
	if err != nil {
		t.Fatalf("ResetWorkspace failed: %v", err)
	}
	if resetStats.UsedBytes != 0 {
		t.Fatalf("expected UsedBytes=0 after reset, got %d", resetStats.UsedBytes)
	}
	if _, err := eng.ExecuteSQL(ctx, `SELECT * FROM notes`, sc, 100); err == nil {
		t.Fatal("expected notes table to be gone after reset")
	}
}

func TestLocalStorageTempViewsCoexistWithWorkspaceTables(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "sales.csv")
	if err := os.WriteFile(csvPath, []byte("region,amount\nUS,100\nEU,250\n"), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	backend, err := NewStorageBackend(StorageConfig{
		Mode:           StorageModeLocal,
		DataDir:        filepath.Join(dir, "ws"),
		MaxWorkspaceMB: 64,
	})
	if err != nil {
		t.Fatalf("NewStorageBackend: %v", err)
	}
	eng := NewWithOptions(Options{Storage: backend})
	ctx := context.Background()

	sc := SessionContext{
		WorkspaceID: 7,
		Sources: []SourceSpec{
			{Name: "sales", Path: csvPath, SourceType: "local", Format: "csv"},
		},
	}

	if _, err := eng.ExecuteSQL(ctx, `CREATE TABLE rollup AS SELECT region, SUM(amount) AS total FROM "sales" GROUP BY region`, sc, 100); err != nil {
		t.Fatalf("CREATE TABLE from temp view failed: %v", err)
	}

	// In a subsequent session WITHOUT sources, the persistent table still exists,
	// while the transient view does not pollute ws_7.duckdb.
	res, err := eng.ExecuteSQL(ctx, `SELECT COUNT(*) FROM rollup`, SessionContext{WorkspaceID: 7}, 100)
	if err != nil || res.RowCount != 1 || res.Rows[0][0] != int64(2) {
		t.Fatalf("expected 2 rows in persisted rollup, got res=%+v err=%v", res, err)
	}
	if _, err := eng.ExecuteSQL(ctx, `SELECT * FROM "sales"`, SessionContext{WorkspaceID: 7}, 100); err == nil {
		t.Fatal("expected transient source view not to persist in workspace file")
	}
}

func TestLocalStorageQuotaEnforcement(t *testing.T) {
	dir := t.TempDir()
	// Pre-create a file larger than a 1-byte quota by setting quotaBytes directly on backend.
	backend := newLocalStorageBackend(StorageConfig{
		Mode:    StorageModeLocal,
		DataDir: dir,
	})
	backend.quotaBytes = 1024 // 1 KB quota for deterministic test
	if err := backend.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	wsFile := backend.workspacePath(5)
	if err := os.WriteFile(wsFile, make([]byte, 2048), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	eng := NewWithOptions(Options{Storage: backend})
	_, err := eng.ExecuteSQL(context.Background(), `SELECT 1`, SessionContext{WorkspaceID: 5}, 10)
	if err == nil || !strings.Contains(err.Error(), "workspace storage quota exceeded") {
		t.Fatalf("expected quota exceeded error, got: %v", err)
	}
}

func TestLocalStorageConcurrentQueriesRaceFree(t *testing.T) {
	dir := t.TempDir()
	backend, err := NewStorageBackend(StorageConfig{
		Mode:           StorageModeLocal,
		DataDir:        dir,
		MaxWorkspaceMB: 64,
	})
	if err != nil {
		t.Fatalf("NewStorageBackend: %v", err)
	}
	eng := NewWithOptions(Options{Storage: backend})
	ctx := context.Background()
	sc := SessionContext{WorkspaceID: 11}

	if _, err := eng.ExecuteSQL(ctx, `CREATE TABLE counter (n INTEGER)`, sc, 10); err != nil {
		t.Fatalf("CREATE TABLE: %v", err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(v int) {
			defer wg.Done()
			if _, err := eng.ExecuteSQL(ctx, `INSERT INTO counter VALUES (1)`, sc, 10); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent query failed: %v", err)
	}

	res, err := eng.ExecuteSQL(ctx, `SELECT COUNT(*) FROM counter`, sc, 10)
	if err != nil || res.Rows[0][0] != int64(8) {
		t.Fatalf("expected 8 rows, got res=%+v err=%v", res, err)
	}
}

func TestDuckLakeStorageValidation(t *testing.T) {
	cases := []struct {
		name    string
		cfg     StorageConfig
		wantErr string
	}{
		{
			name:    "missing data path and catalog",
			cfg:     StorageConfig{Mode: StorageModeDuckLake},
			wantErr: "DUCKLAKE_DATA_PATH is required",
		},
		{
			name: "non-object-store data path",
			cfg: StorageConfig{
				Mode:               StorageModeDuckLake,
				DuckLakeDataPath:   "/tmp/local/path",
				DuckLakeCatalogURL: "postgres://user:pass@localhost:5432/ducklens",
			},
			wantErr: "object-store URI",
		},
		{
			name: "missing catalog URL",
			cfg: StorageConfig{
				Mode:             StorageModeDuckLake,
				DuckLakeDataPath: "s3://my-bucket/ducklens",
			},
			wantErr: "DUCKLAKE_CATALOG_URL",
		},
		{
			name: "in-memory sqlite catalog rejected",
			cfg: StorageConfig{
				Mode:               StorageModeDuckLake,
				DuckLakeDataPath:   "s3://my-bucket/ducklens",
				DuckLakeCatalogURL: "sqlite::memory:",
			},
			wantErr: "in-memory SQLite",
		},
		{
			name: "valid postgres catalog + s3 data path",
			cfg: StorageConfig{
				Mode:               StorageModeDuckLake,
				DuckLakeDataPath:   "s3://my-bucket/ducklens/",
				DuckLakeCatalogURL: "postgres://ducklens:secret@db.internal:5432/ducklens?sslmode=disable",
			},
		},
		{
			name: "valid file sqlite catalog + s3 data path",
			cfg: StorageConfig{
				Mode:               StorageModeDuckLake,
				DuckLakeDataPath:   "s3://my-bucket/ducklens",
				DuckLakeCatalogURL: "sqlite:storage/ducklake_catalog.sqlite",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, err := NewStorageBackend(tc.cfg)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			stats, err := b.Stats(3)
			if err != nil {
				t.Fatalf("Stats: %v", err)
			}
			if stats.Mode != StorageModeDuckLake || stats.Location != "s3://my-bucket/ducklens/ws_3" {
				t.Fatalf("unexpected ducklake stats: %+v", stats)
			}
		})
	}
}

func TestInvalidStorageMode(t *testing.T) {
	_, err := NewStorageBackend(StorageConfig{Mode: "bogus"})
	if err == nil || !strings.Contains(err.Error(), "invalid DUCKLENS_STORAGE_MODE") {
		t.Fatalf("expected invalid mode error, got %v", err)
	}
}
