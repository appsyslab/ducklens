package duckengine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func newTestLocalEngine(t *testing.T, opts Options) *Engine {
	t.Helper()
	if opts.Storage == nil {
		backend, err := NewStorageBackend(StorageConfig{
			Mode:           StorageModeLocal,
			DataDir:        t.TempDir(),
			MaxWorkspaceMB: 256,
			MinFreeDiskMB:  0,
		})
		if err != nil {
			t.Fatalf("NewStorageBackend: %v", err)
		}
		opts.Storage = backend
	}
	if opts.QueryTimeout == 0 {
		opts.QueryTimeout = 10 * time.Second
	}
	eng := NewWithOptions(opts)
	t.Cleanup(func() { _ = eng.Close() })
	return eng
}

func TestSessionPool_ReuseHitsAndCanonicalFingerprint(t *testing.T) {
	eng := newTestLocalEngine(t, Options{})
	ctx := context.Background()

	dir := t.TempDir()
	csvA := filepath.Join(dir, "a.csv")
	csvB := filepath.Join(dir, "b.csv")
	if err := os.WriteFile(csvA, []byte("id,val\n1,10\n2,20\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(csvB, []byte("id,val\n3,30\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sc1 := SessionContext{
		UserID:      7,
		WorkspaceID: 101,
		Sources: []SourceSpec{
			{Name: "src_a", Path: csvA, SourceType: "local", Format: "csv"},
			{Name: "src_b", Path: csvB, SourceType: "local", Format: "csv"},
		},
	}

	// First query: cache miss.
	res, err := eng.ExecuteSQL(ctx, `SELECT SUM(val) AS total FROM "src_a"`, sc1, 10)
	if err != nil {
		t.Fatalf("first query failed: %v", err)
	}
	if len(res.Rows) != 1 || fmt.Sprint(res.Rows[0][0]) != "30" {
		t.Fatalf("unexpected first result: %+v", res.Rows)
	}

	// Second query with same context: cache hit.
	if _, err := eng.ExecuteSQL(ctx, `SELECT COUNT(*) FROM "src_b"`, sc1, 10); err != nil {
		t.Fatalf("second query failed: %v", err)
	}

	// Third query with reordered sources: identical canonical fingerprint -> cache hit.
	scReordered := SessionContext{
		UserID:      7,
		WorkspaceID: 101,
		Sources: []SourceSpec{
			{Name: "src_b", Path: csvB, SourceType: "local", Format: "csv"},
			{Name: "src_a", Path: csvA, SourceType: "local", Format: "csv"},
		},
	}
	if _, err := eng.ExecuteSQL(ctx, `SELECT 1`, scReordered, 10); err != nil {
		t.Fatalf("reordered query failed: %v", err)
	}

	stats := eng.PoolStats()
	if stats.ActiveSessions != 1 {
		t.Fatalf("expected 1 active session, got %+v", stats)
	}
	if stats.Misses != 1 || stats.Hits != 2 {
		t.Fatalf("expected misses=1 hits=2, got %+v", stats)
	}
}

func TestSessionPool_FingerprintInvalidation(t *testing.T) {
	eng := newTestLocalEngine(t, Options{})
	ctx := context.Background()

	dir := t.TempDir()
	csvPath := filepath.Join(dir, "data.csv")
	if err := os.WriteFile(csvPath, []byte("a,b\n1,2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	base := SessionContext{
		UserID:      1,
		WorkspaceID: 10,
		Sources: []SourceSpec{
			{Name: "tbl", Path: csvPath, SourceType: "local", Format: "csv"},
		},
	}
	if _, err := eng.ExecuteSQL(ctx, `SELECT * FROM "tbl"`, base, 10); err != nil {
		t.Fatalf("base query failed: %v", err)
	}

	// 1. SourceOptions change invalidates session.
	headerFalse := false
	withOpts := base
	withOpts.Sources = []SourceSpec{
		{
			Name:       "tbl",
			Path:       csvPath,
			SourceType: "local",
			Format:     "csv",
			Options:    SourceOptions{Header: &headerFalse},
		},
	}
	if _, err := eng.ExecuteSQL(ctx, `SELECT COUNT(*) FROM "tbl"`, withOpts, 10); err != nil {
		t.Fatalf("withOpts query failed: %v", err)
	}
	stats := eng.PoolStats()
	if stats.Misses != 2 || stats.Evictions < 1 {
		t.Fatalf("expected fingerprint invalidation on SourceOptions change, got %+v", stats)
	}

	// 2. Fingerprints differ across secrets, UC connections, and strictUC.
	fpBase := eng.sessionFingerprint(base, false)
	withSecret := base
	withSecret.Secrets = []S3SecretSpec{{Name: "prod", AuthType: "anonymous", Region: "us-east-1"}}
	if eng.sessionFingerprint(withSecret, false) == fpBase {
		t.Fatal("expected secret change to alter fingerprint")
	}
	withUC := base
	withUC.UCConnections = []UCSpec{{Name: "uc1", Endpoint: "https://example.invalid", CatalogName: "main"}}
	if eng.sessionFingerprint(withUC, false) == fpBase {
		t.Fatal("expected UC connection change to alter fingerprint")
	}
	if eng.sessionFingerprint(base, true) == fpBase {
		t.Fatal("expected strictUC change to alter fingerprint")
	}
}

func TestSessionPool_TaintOnErrorAndCancelQuery(t *testing.T) {
	eng := newTestLocalEngine(t, Options{QueryTimeout: 10 * time.Second})
	ctx := context.Background()
	sc := SessionContext{UserID: 5, WorkspaceID: 20}

	// Warm session.
	if _, err := eng.ExecuteSQL(ctx, `SELECT 1`, sc, 10); err != nil {
		t.Fatalf("warm query failed: %v", err)
	}
	if stats := eng.PoolStats(); stats.ActiveSessions != 1 {
		t.Fatalf("expected 1 active session, got %+v", stats)
	}

	// SQL error should taint and evict the pooled session immediately.
	if _, err := eng.ExecuteSQL(ctx, `SELECT * FROM nonexistent_table_xyz`, sc, 10); err == nil {
		t.Fatal("expected SQL error")
	}
	if stats := eng.PoolStats(); stats.ActiveSessions != 0 || stats.Evictions < 1 {
		t.Fatalf("expected tainted session to be evicted on SQL error, got %+v", stats)
	}

	// Re-warm session, then cancel an in-flight query via CancelQuery.
	if _, err := eng.ExecuteSQL(ctx, `SELECT 1`, sc, 10); err != nil {
		t.Fatalf("re-warm query failed: %v", err)
	}

	queryID := "cancel-pool-test"
	errCh := make(chan error, 1)
	go func() {
		// Heavy cross-join query that takes long enough to cancel reliably.
		_, err := eng.ExecuteSQLWithID(ctx, queryID, `SELECT COUNT(*) FROM range(100000) a, range(100000) b`, sc, 10)
		errCh <- err
	}()

	deadline := time.Now().Add(3 * time.Second)
	cancelled := false
	for time.Now().Before(deadline) {
		if eng.CancelQuery(sc.UserID, queryID) {
			cancelled = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !cancelled {
		t.Fatal("CancelQuery did not find in-flight query")
	}

	if err := <-errCh; err == nil {
		t.Fatal("expected cancelled query to return an error")
	}
	if stats := eng.PoolStats(); stats.ActiveSessions != 0 {
		t.Fatalf("expected cancelled session to be evicted, got %+v", stats)
	}

	// Subsequent query must succeed with a fresh session.
	res, err := eng.ExecuteSQL(ctx, `SELECT 42 AS answer`, sc, 10)
	if err != nil {
		t.Fatalf("post-cancel query failed: %v", err)
	}
	if len(res.Rows) != 1 || fmt.Sprint(res.Rows[0][0]) != "42" {
		t.Fatalf("unexpected post-cancel result: %+v", res.Rows)
	}
}

func TestSessionPool_IdleTTLExpiry(t *testing.T) {
	eng := newTestLocalEngine(t, Options{
		SessionIdleTTL: 60 * time.Millisecond,
	})
	ctx := context.Background()
	sc := SessionContext{UserID: 1, WorkspaceID: 30}

	if _, err := eng.ExecuteSQL(ctx, `SELECT 1`, sc, 10); err != nil {
		t.Fatalf("initial query failed: %v", err)
	}
	if stats := eng.PoolStats(); stats.ActiveSessions != 1 {
		t.Fatalf("expected 1 active session, got %+v", stats)
	}

	// Wait for background reaper to evict the idle session.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if eng.PoolStats().ActiveSessions == 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	stats := eng.PoolStats()
	if stats.ActiveSessions != 0 || stats.Evictions < 1 {
		t.Fatalf("expected idle session to be reaped, got %+v", stats)
	}

	// Next query rebuilds cleanly (miss #2).
	if _, err := eng.ExecuteSQL(ctx, `SELECT 2`, sc, 10); err != nil {
		t.Fatalf("post-expiry query failed: %v", err)
	}
	if stats := eng.PoolStats(); stats.Misses != 2 {
		t.Fatalf("expected misses=2 after TTL expiry, got %+v", stats)
	}
}

func TestSessionPool_LRUEvictionCap(t *testing.T) {
	eng := newTestLocalEngine(t, Options{
		MaxPooledSessions: 2,
	})
	ctx := context.Background()

	sc1 := SessionContext{UserID: 1, WorkspaceID: 1}
	sc2 := SessionContext{UserID: 1, WorkspaceID: 2}
	sc3 := SessionContext{UserID: 1, WorkspaceID: 3}

	if _, err := eng.ExecuteSQL(ctx, `SELECT 1`, sc1, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.ExecuteSQL(ctx, `SELECT 2`, sc2, 10); err != nil {
		t.Fatal(err)
	}
	// Touch sc1 so sc2 becomes least recently used.
	if _, err := eng.ExecuteSQL(ctx, `SELECT 1`, sc1, 10); err != nil {
		t.Fatal(err)
	}
	// Adding sc3 should evict sc2, keeping ActiveSessions == 2.
	if _, err := eng.ExecuteSQL(ctx, `SELECT 3`, sc3, 10); err != nil {
		t.Fatal(err)
	}

	stats := eng.PoolStats()
	if stats.ActiveSessions != 2 || stats.Evictions < 1 {
		t.Fatalf("expected 2 active sessions and >=1 LRU eviction, got %+v", stats)
	}

	// sc1 should still be a hit.
	hitsBefore := stats.Hits
	if _, err := eng.ExecuteSQL(ctx, `SELECT 1`, sc1, 10); err != nil {
		t.Fatal(err)
	}
	if eng.PoolStats().Hits != hitsBefore+1 {
		t.Fatalf("expected sc1 to remain cached (LRU evicted sc2), stats=%+v", eng.PoolStats())
	}
}

func TestSessionPool_StorageMaintenanceNoDeadlock(t *testing.T) {
	eng := newTestLocalEngine(t, Options{})
	ctx := context.Background()
	sc := SessionContext{UserID: 2, WorkspaceID: 42}

	if _, err := eng.ExecuteSQL(ctx, `CREATE TABLE notes AS SELECT 1 AS id, 'hello' AS body`, sc, 10); err != nil {
		t.Fatalf("create table failed: %v", err)
	}
	if eng.PoolStats().ActiveSessions != 1 {
		t.Fatalf("expected warm session before maintenance")
	}

	// CompactWorkspace must evict pooled session and complete without deadlock.
	if _, err := eng.CompactWorkspace(ctx, sc.WorkspaceID); err != nil {
		t.Fatalf("CompactWorkspace failed: %v", err)
	}
	if eng.PoolStats().ActiveSessions != 0 {
		t.Fatalf("expected 0 active sessions after CompactWorkspace")
	}

	// Query again and verify table persisted.
	res, err := eng.ExecuteSQL(ctx, `SELECT COUNT(*) FROM notes`, sc, 10)
	if err != nil {
		t.Fatalf("post-compact query failed: %v", err)
	}
	if len(res.Rows) != 1 || fmt.Sprint(res.Rows[0][0]) != "1" {
		t.Fatalf("unexpected post-compact row count: %+v", res.Rows)
	}

	// Explicit InvalidateWorkspace.
	eng.InvalidateWorkspace(sc.WorkspaceID)
	if eng.PoolStats().ActiveSessions != 0 {
		t.Fatalf("expected 0 active sessions after InvalidateWorkspace")
	}

	// Re-warm then ResetWorkspace.
	if _, err := eng.ExecuteSQL(ctx, `SELECT COUNT(*) FROM notes`, sc, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.ResetWorkspace(ctx, sc.WorkspaceID); err != nil {
		t.Fatalf("ResetWorkspace failed: %v", err)
	}
	if _, err := eng.ExecuteSQL(ctx, `SELECT COUNT(*) FROM notes`, sc, 10); err == nil {
		t.Fatal("expected notes table to be gone after ResetWorkspace")
	}

	// Re-warm then DeleteWorkspaceStorage.
	if _, err := eng.ExecuteSQL(ctx, `CREATE TABLE tmp_t AS SELECT 1 AS x`, sc, 10); err != nil {
		t.Fatal(err)
	}
	if err := eng.DeleteWorkspaceStorage(sc.WorkspaceID); err != nil {
		t.Fatalf("DeleteWorkspaceStorage failed: %v", err)
	}
	if eng.PoolStats().ActiveSessions != 0 {
		t.Fatalf("expected 0 active sessions after DeleteWorkspaceStorage")
	}
}

func TestSessionPool_ConcurrentSameAndDifferentWorkspaces(t *testing.T) {
	eng := newTestLocalEngine(t, Options{MaxPooledSessions: 8})
	ctx := context.Background()

	var wg sync.WaitGroup
	errCh := make(chan error, 64)

	// 4 workspaces x 4 concurrent workers each + interleaved ListWorkspaceTables.
	for ws := int64(1); ws <= 4; ws++ {
		for w := 0; w < 4; w++ {
			wg.Add(1)
			go func(wsID int64, worker int) {
				defer wg.Done()
				sc := SessionContext{UserID: 10, WorkspaceID: wsID}
				for i := 0; i < 5; i++ {
					res, err := eng.ExecuteSQL(ctx, fmt.Sprintf(`SELECT %d + %d AS v`, wsID, i), sc, 10)
					if err != nil {
						errCh <- fmt.Errorf("ws=%d worker=%d iter=%d: %w", wsID, worker, i, err)
						return
					}
					if len(res.Rows) != 1 {
						errCh <- fmt.Errorf("ws=%d unexpected rows: %+v", wsID, res.Rows)
						return
					}
				}
			}(ws, w)
		}
	}

	// Interleave ListWorkspaceTables (UserID=0) on workspace 1 to verify
	// cross-key eviction on the same workspace never deadlocks under -race.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 5; i++ {
			if _, err := eng.ListWorkspaceTables(ctx, 1); err != nil {
				errCh <- fmt.Errorf("ListWorkspaceTables: %w", err)
				return
			}
		}
	}()

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}

func TestSessionPool_SandboxedModeAndSummarizeCleanup(t *testing.T) {
	allowedDir := t.TempDir()
	csvPath := filepath.Join(allowedDir, "metrics.csv")
	if err := os.WriteFile(csvPath, []byte("k,v\na,1\nb,2\nc,3\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	eng := newTestLocalEngine(t, Options{
		SandboxEnabled: true,
		AllowedDirs:    []string{allowedDir},
	})
	ctx := context.Background()
	sc := SessionContext{
		UserID:      9,
		WorkspaceID: 77,
		Sources: []SourceSpec{
			{Name: "metrics", Path: csvPath, SourceType: "local", Format: "csv"},
		},
	}

	// Warm pooled session in sandboxed mode.
	if _, err := eng.ExecuteSQL(ctx, `SELECT COUNT(*) FROM "metrics"`, sc, 10); err != nil {
		t.Fatalf("sandboxed query 1 failed: %v", err)
	}

	// SummarizeSource reuses pooled session and cleans up _ducklens_sum_src.
	sum, err := eng.SummarizeSource(ctx, "metrics", sc, 100)
	if err != nil {
		t.Fatalf("SummarizeSource failed: %v", err)
	}
	if len(sum.Columns) != 2 {
		t.Fatalf("expected 2 summary columns, got %d", len(sum.Columns))
	}

	// Verify _ducklens_sum_src temp table was dropped on the reused session.
	if _, err := eng.ExecuteSQL(ctx, `SELECT * FROM _ducklens_sum_src`, sc, 10); err == nil {
		t.Fatal("expected _ducklens_sum_src temp table to be dropped after SummarizeSource")
	}

	// Re-warm and verify sandbox lockdown still blocks forbidden statements.
	if _, err := eng.ExecuteSQL(ctx, `SELECT 1`, sc, 10); err != nil {
		t.Fatalf("sandboxed re-warm failed: %v", err)
	}
	if _, err := eng.ExecuteSQL(ctx, `SET memory_limit = '100GB'`, sc, 10); err == nil {
		t.Fatal("expected sandbox SQL validator to reject SET statement")
	}
}

func TestSessionPool_BypassForEphemeralAndDisabledPool(t *testing.T) {
	eng := newTestLocalEngine(t, Options{})
	ctx := context.Background()

	// WorkspaceID <= 0 bypasses pooling.
	if _, err := eng.ExecuteSQL(ctx, `SELECT 1`, SessionContext{UserID: 1, WorkspaceID: 0}, 10); err != nil {
		t.Fatal(err)
	}
	if eng.PoolStats().ActiveSessions != 0 {
		t.Fatalf("expected WorkspaceID=0 to bypass pool, stats=%+v", eng.PoolStats())
	}

	// Profile: true bypasses pooling even for WorkspaceID > 0 and does not deadlock with warm session.
	sc := SessionContext{UserID: 1, WorkspaceID: 55}
	if _, err := eng.ExecuteSQL(ctx, `SELECT 1`, sc, 10); err != nil {
		t.Fatal(err)
	}
	res, err := eng.ExecuteSQLWithOptions(ctx, `SELECT 1 AS ok`, sc, ExecuteSQLOptions{MaxRows: 10, Profile: true})
	if err != nil {
		t.Fatalf("profiled query failed: %v", err)
	}
	if res.Profile == nil {
		t.Fatal("expected query profile to be populated")
	}

	// DisableSessionPool: true never pools.
	disabledEng := newTestLocalEngine(t, Options{DisableSessionPool: true})
	if _, err := disabledEng.ExecuteSQL(ctx, `SELECT 1`, sc, 10); err != nil {
		t.Fatal(err)
	}
	if stats := disabledEng.PoolStats(); stats.ActiveSessions != 0 || stats.Hits != 0 || stats.Misses != 0 {
		t.Fatalf("expected disabled pool to stay empty, got %+v", stats)
	}
}
