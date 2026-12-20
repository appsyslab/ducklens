package duckengine

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func createBenchmarkParquetFixtures(b *testing.B, count int) []SourceSpec {
	b.Helper()
	dir := b.TempDir()
	eng := NewWithOptions(Options{
		QueryTimeout:       30 * time.Second,
		DisableSessionPool: true,
	})
	defer eng.Close()

	ctx := context.Background()
	sources := make([]SourceSpec, 0, count)
	for i := 0; i < count; i++ {
		p := filepath.Join(dir, fmt.Sprintf("dataset_%d.parquet", i))
		stmt := fmt.Sprintf(
			`COPY (SELECT i AS id, 'cat_' || (i %% 10) AS category, (i * 1.5)::DOUBLE AS amount FROM range(1000) t(i)) TO %s (FORMAT PARQUET)`,
			quoteLiteral(p),
		)
		if _, err := eng.ExecuteSQL(ctx, stmt, SessionContext{}, 10); err != nil {
			b.Fatalf("creating parquet fixture %d: %v", i, err)
		}
		sources = append(sources, SourceSpec{
			Name:       fmt.Sprintf("dataset_%d", i),
			Path:       p,
			SourceType: "local",
			Format:     "parquet",
		})
	}
	return sources
}

func runSessionPoolBench(b *testing.B, disablePool bool, query string, sources []SourceSpec) {
	b.Helper()
	backend, err := NewStorageBackend(StorageConfig{
		Mode:           StorageModeLocal,
		DataDir:        b.TempDir(),
		MaxWorkspaceMB: 512,
		MinFreeDiskMB:  0,
	})
	if err != nil {
		b.Fatalf("NewStorageBackend: %v", err)
	}

	eng := NewWithOptions(Options{
		QueryTimeout:       30 * time.Second,
		Storage:            backend,
		DisableSessionPool: disablePool,
	})
	defer eng.Close()

	ctx := context.Background()
	sc := SessionContext{
		UserID:      1,
		WorkspaceID: 1,
		Sources:     sources,
	}

	// Warm up workspace file (and prepared session when pooled).
	if _, err := eng.ExecuteSQL(ctx, query, sc, 100); err != nil {
		b.Fatalf("warmup query failed: %v", err)
	}

	latencies := make([]time.Duration, 0, b.N)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		if _, err := eng.ExecuteSQL(ctx, query, sc, 100); err != nil {
			b.Fatalf("benchmark query failed: %v", err)
		}
		latencies = append(latencies, time.Since(start))
	}
	b.StopTimer()

	if len(latencies) > 0 {
		sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
		p50 := latencies[int(float64(len(latencies)-1)*0.50)]
		p95 := latencies[int(float64(len(latencies)-1)*0.95)]
		b.ReportMetric(float64(p50.Microseconds())/1000.0, "p50-ms")
		b.ReportMetric(float64(p95.Microseconds())/1000.0, "p95-ms")
	}
}

func BenchmarkSessionPool_Select1_Unpooled(b *testing.B) {
	runSessionPoolBench(b, true, `SELECT 1 AS ok`, nil)
}

func BenchmarkSessionPool_Select1_Pooled(b *testing.B) {
	runSessionPoolBench(b, false, `SELECT 1 AS ok`, nil)
}

func BenchmarkSessionPool_ParquetView_Unpooled(b *testing.B) {
	sources := createBenchmarkParquetFixtures(b, 5)
	runSessionPoolBench(b, true, `SELECT category, COUNT(*) AS cnt, AVG(amount) AS avg_amt FROM "dataset_0" GROUP BY category ORDER BY category`, sources)
}

func BenchmarkSessionPool_ParquetView_Pooled(b *testing.B) {
	sources := createBenchmarkParquetFixtures(b, 5)
	runSessionPoolBench(b, false, `SELECT category, COUNT(*) AS cnt, AVG(amount) AS avg_amt FROM "dataset_0" GROUP BY category ORDER BY category`, sources)
}
