package duckengine

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type stubExternalStorage struct {
	policy StorageSandboxPolicy
}

func (s *stubExternalStorage) Mode() string                                           { return "stub-external" }
func (s *stubExternalStorage) Validate() error                                        { return nil }
func (s *stubExternalStorage) PrepareSession(_ int64) (func(), error)                 { return func() {}, nil }
func (s *stubExternalStorage) Attach(_ context.Context, _ *sql.Conn, _ *Engine, _ int64) error {
	return nil
}
func (s *stubExternalStorage) Stats(workspaceID int64) (StorageStats, error) {
	return StorageStats{Mode: "stub-external", WorkspaceID: workspaceID}, nil
}
func (s *stubExternalStorage) Compact(_ context.Context, _ *Engine, _ int64) (StorageStats, error) {
	return StorageStats{}, nil
}
func (s *stubExternalStorage) Reset(_ context.Context, _ int64) (StorageStats, error) {
	return StorageStats{}, nil
}
func (s *stubExternalStorage) DeleteWorkspace(_ int64) error          { return nil }
func (s *stubExternalStorage) SandboxPolicy() StorageSandboxPolicy    { return s.policy }

func TestValidateUserSQL(t *testing.T) {
	blocked := []struct {
		name string
		sql  string
	}{
		{"install", "INSTALL httpfs"},
		{"force install", "FORCE INSTALL httpfs"},
		{"load", "LOAD httpfs"},
		{"attach", "ATTACH '/tmp/evil.db' AS evil"},
		{"detach", "DETACH ws"},
		{"pragma", "PRAGMA version"},
		{"set", "SET enable_external_access = true"},
		{"reset", "RESET allowed_directories"},
		{"export database", "EXPORT DATABASE '/tmp/dump'"},
		{"copy query to", "COPY (SELECT 1) TO '/tmp/out.csv'"},
		{"copy table to", "COPY my_table TO '/tmp/out.parquet' (FORMAT PARQUET)"},
		{"create secret", "CREATE OR REPLACE SECRET s (TYPE s3)"},
		{"drop secret", "DROP SECRET IF EXISTS s"},
		{"multi-statement injection", "SELECT 1; SET enable_external_access = true"},
		{"comment obfuscated set", "/* harmless */ -- line\n  SET memory_limit = '100GB'"},
		{"nested block comment", "/* outer /* inner */ still outer */ PRAGMA database_list"},
		{"second statement copy to", "SELECT 42; COPY (SELECT 1) TO '/tmp/x.csv'"},
		{"dollar quote then set", "SELECT $$hello; world$$; SET threads = 1"},
	}

	for _, tc := range blocked {
		t.Run("blocked/"+tc.name, func(t *testing.T) {
			if err := ValidateUserSQL(tc.sql); err == nil {
				t.Fatalf("expected SQL to be rejected: %q", tc.sql)
			}
		})
	}

	allowed := []struct {
		name string
		sql  string
	}{
		{"simple select", "SELECT 1 AS a, 2 AS b"},
		{"keywords in string literal", "SELECT 'SET enable_external_access = true; COPY (SELECT 1) TO /tmp/x' AS msg"},
		{"escaped single quote", "SELECT 'it''s; SET x = 1' AS msg"},
		{"quoted identifier", `SELECT "set", "pragma" FROM "attach"`},
		{"dollar quoted string with semicolon", "SELECT $$SELECT 1; SET x = 1;$$ AS body"},
		{"create table", "CREATE TABLE ws.items AS SELECT 1 AS id"},
		{"create temp view", "CREATE OR REPLACE TEMP VIEW v AS SELECT 1"},
		{"comment containing set", "-- SET x = 1\nSELECT 1"},
		{"multiline cte", "WITH cte AS (SELECT 1 AS x) SELECT * FROM cte;"},
	}

	for _, tc := range allowed {
		t.Run("allowed/"+tc.name, func(t *testing.T) {
			if err := ValidateUserSQL(tc.sql); err != nil {
				t.Fatalf("expected SQL to be allowed (%q), got error: %v", tc.sql, err)
			}
		})
	}
}

func TestSandboxBlocksHostReadsAndStatements(t *testing.T) {
	allowedDir := t.TempDir()
	outsideDir := t.TempDir()
	tempDir := t.TempDir()

	allowedCSV := filepath.Join(allowedDir, "ok.csv")
	if err := os.WriteFile(allowedCSV, []byte("id,name\n1,alice\n"), 0o644); err != nil {
		t.Fatalf("write allowed csv: %v", err)
	}
	outsideCSV := filepath.Join(outsideDir, "secret.csv")
	if err := os.WriteFile(outsideCSV, []byte("secret\ntop-secret-value\n"), 0o644); err != nil {
		t.Fatalf("write outside csv: %v", err)
	}

	engine := NewWithOptions(Options{
		QueryTimeout:   15 * time.Second,
		TempDir:        tempDir,
		Storage:        &MemoryStorageBackend{},
		SandboxEnabled: true,
		AllowedDirs:    []string{allowedDir},
	})

	ctx := context.Background()
	sc := SessionContext{}

	// 1. Allowed CSV read succeeds.
	res, err := engine.ExecuteSQL(ctx, fmt.Sprintf("SELECT * FROM read_csv(%s)", quoteLiteral(allowedCSV)), sc, 10)
	if err != nil {
		t.Fatalf("expected allowed dir CSV read to succeed, got: %v", err)
	}
	if res.RowCount != 1 {
		t.Fatalf("expected 1 row from allowed csv, got %d", res.RowCount)
	}

	// 2. Outside-allowlist CSV read is blocked.
	if _, err := engine.ExecuteSQL(ctx, fmt.Sprintf("SELECT * FROM read_csv(%s)", quoteLiteral(outsideCSV)), sc, 10); err == nil {
		t.Fatalf("expected outside-allowlist CSV read to be blocked")
	}

	// 3. read_text('/etc/passwd') is blocked.
	if _, err := engine.ExecuteSQL(ctx, "SELECT * FROM read_text('/etc/passwd')", sc, 10); err == nil {
		t.Fatalf("expected read_text('/etc/passwd') to be blocked")
	}

	// 4. COPY ... TO is blocked.
	outFile := filepath.Join(allowedDir, "pwn.csv")
	if _, err := engine.ExecuteSQL(ctx, fmt.Sprintf("COPY (SELECT 1) TO %s", quoteLiteral(outFile)), sc, 10); err == nil {
		t.Fatalf("expected user COPY ... TO to be blocked")
	}

	// 5. SET / PRAGMA / INSTALL / LOAD / ATTACH / multi-statement injection are blocked.
	for _, q := range []string{
		"SET enable_external_access = true",
		"PRAGMA version",
		"INSTALL httpfs",
		"LOAD httpfs",
		fmt.Sprintf("ATTACH %s AS bad", quoteLiteral(filepath.Join(outsideDir, "bad.db"))),
		"SELECT 1; SET threads = 1",
	} {
		if _, err := engine.ExecuteSQL(ctx, q, sc, 10); err == nil {
			t.Fatalf("expected query %q to be blocked in sandboxed mode", q)
		}
	}

	// 6. ExportParquet still works in sandboxed mode via trusted internal path.
	parquetBytes, err := engine.ExportParquet(ctx, fmt.Sprintf("SELECT * FROM read_csv(%s)", quoteLiteral(allowedCSV)), sc)
	if err != nil {
		t.Fatalf("expected ExportParquet to succeed in sandboxed mode, got: %v", err)
	}
	if len(parquetBytes) < 4 || string(parquetBytes[:4]) != "PAR1" {
		t.Fatalf("expected valid PAR1 parquet header, got %d bytes", len(parquetBytes))
	}

	// 7. ExportParquet rejects injected statements.
	if _, err := engine.ExportParquet(ctx, "SELECT 1; SET enable_external_access = true", sc); err == nil {
		t.Fatalf("expected ExportParquet to reject multi-statement SET injection")
	}

	// 8. Query profiling still works in sandboxed mode.
	profRes, err := engine.ExecuteSQLWithOptions(ctx, "SELECT 1 + 1 AS total", sc, ExecuteSQLOptions{
		MaxRows: 10,
		Profile: true,
	})
	if err != nil {
		t.Fatalf("expected profiled query to succeed in sandboxed mode, got: %v", err)
	}
	if profRes.Profile == nil {
		t.Fatalf("expected non-nil QueryProfile when Profile=true in sandboxed mode")
	}
}

func TestSandboxAllowsLocalWorkspaceTablesAndBlocksOutsideFiles(t *testing.T) {
	wsDir := t.TempDir()
	outsideDir := t.TempDir()
	tempDir := t.TempDir()

	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret-content\n"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}

	backend, err := NewStorageBackend(StorageConfig{
		Mode:    StorageModeLocal,
		DataDir: wsDir,
	})
	if err != nil {
		t.Fatalf("new local backend: %v", err)
	}

	engine := NewWithOptions(Options{
		QueryTimeout:   15 * time.Second,
		TempDir:        tempDir,
		Storage:        backend,
		SandboxEnabled: true,
	})

	ctx := context.Background()
	sc := SessionContext{WorkspaceID: 42}

	if _, err := engine.ExecuteSQL(ctx, "CREATE TABLE metrics AS SELECT 1 AS id, 'ok' AS status", sc, 10); err != nil {
		t.Fatalf("expected workspace table creation to succeed in sandboxed mode: %v", err)
	}

	res, err := engine.ExecuteSQL(ctx, "SELECT id, status FROM metrics", sc, 10)
	if err != nil {
		t.Fatalf("expected workspace table query to succeed: %v", err)
	}
	if res.RowCount != 1 {
		t.Fatalf("expected 1 row from workspace table, got %d", res.RowCount)
	}

	if _, err := engine.ExecuteSQL(ctx, fmt.Sprintf("SELECT * FROM read_text(%s)", quoteLiteral(outsideFile)), sc, 10); err == nil {
		t.Fatalf("expected outside host file read to be blocked when using LocalStorageBackend in sandboxed mode")
	}
}

func TestSandboxExternalStorageBlocksLocalHostReads(t *testing.T) {
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret-content\n"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}

	// Case A: External storage with NO local allowed dirs -> LocalFileSystem disabled.
	engineNoLocal := NewWithOptions(Options{
		QueryTimeout: 15 * time.Second,
		Storage: &stubExternalStorage{
			policy: StorageSandboxPolicy{
				NeedsExternalAccess: true,
			},
		},
		SandboxEnabled: true,
	})

	if _, err := engineNoLocal.ExecuteSQL(context.Background(), fmt.Sprintf("SELECT * FROM read_text(%s)", quoteLiteral(outsideFile)), SessionContext{}, 10); err == nil {
		t.Fatalf("expected outside local file read to fail when NeedsExternalAccess=true and no local allowed dirs")
	}

	// Case B: External storage WITH a local temp/catalog dir -> outside local files STILL blocked.
	allowedDir := t.TempDir()
	allowedFile := filepath.Join(allowedDir, "allowed.csv")
	if err := os.WriteFile(allowedFile, []byte("a\n1\n"), 0o644); err != nil {
		t.Fatalf("write allowed file: %v", err)
	}

	engineWithLocal := NewWithOptions(Options{
		QueryTimeout: 15 * time.Second,
		TempDir:      t.TempDir(),
		Storage: &stubExternalStorage{
			policy: StorageSandboxPolicy{
				AllowedDirs:         []string{allowedDir},
				NeedsExternalAccess: true,
			},
		},
		SandboxEnabled: true,
	})

	res, err := engineWithLocal.ExecuteSQL(context.Background(), fmt.Sprintf("SELECT * FROM read_csv(%s)", quoteLiteral(allowedFile)), SessionContext{}, 10)
	if err != nil {
		t.Fatalf("expected allowed dir file read to succeed, got: %v", err)
	}
	if res.RowCount != 1 {
		t.Fatalf("expected 1 row, got %d", res.RowCount)
	}

	if _, err := engineWithLocal.ExecuteSQL(context.Background(), fmt.Sprintf("SELECT * FROM read_text(%s)", quoteLiteral(outsideFile)), SessionContext{}, 10); err == nil {
		t.Fatalf("expected outside local file read to be blocked even when NeedsExternalAccess=true")
	} else if !strings.Contains(strings.ToLower(err.Error()), "permission") && !strings.Contains(strings.ToLower(err.Error()), "disabled") && !strings.Contains(strings.ToLower(err.Error()), "allowed") {
		t.Logf("blocked with error: %v", err)
	}
}

func TestValidateUserSQLHardenedFunctionsAndStatements(t *testing.T) {
	blocked := []string{
		"CALL duckdb_secrets()",
		"COPY t FROM '/tmp/x.csv'",
		"SELECT getenv('APP_KEY')",
		"SELECT current_setting('enable_external_access')",
		"SELECT * FROM duckdb_secrets()",
		"SELECT * FROM duckdb_settings()",
		"SELECT * FROM duckdb_databases()",
		"SELECT * FROM read_text('/etc/passwd')",
		"SELECT * FROM read_blob('/etc/passwd')",
		"SELECT * FROM pragma_database_list()",
	}
	for _, sql := range blocked {
		if err := ValidateUserSQL(sql); err == nil {
			t.Fatalf("expected %q to be blocked by ValidateUserSQL", sql)
		}
	}

	prefixes := sessionAllowedRemotePrefixes(&stubExternalStorage{
		policy: StorageSandboxPolicy{NeedsExternalAccess: true},
	}, SessionContext{})
	for _, p := range prefixes {
		if p == "http://" || p == "https://" {
			t.Fatalf("did not expect %q in object-store-only remote prefixes: %v", p, prefixes)
		}
	}
}
