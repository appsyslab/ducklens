# DuckDB Prepared Session Pool Benchmarks

This directory documents the latency and allocation impact of DuckLens's prepared DuckDB session pool (`duckengine/session_pool.go`) compared to opening a fresh DuckDB database, attaching the local workspace catalog (`ws_<id>.duckdb`), and recreating source views on every query (`Options{DisableSessionPool: true}`).

## Benchmark Setup

- **Hardware / OS:** Apple M1 Pro (`darwin/arm64`, 10 cores)
- **Storage Backend:** `LocalStorageBackend` (`ws_1.duckdb` in a temporary directory)
- **Workloads:**
  1. `Select1`: `SELECT 1 AS ok` against a warm persistent workspace (`WorkspaceID: 1`).
  2. `ParquetView`: `SELECT category, COUNT(*) AS cnt, AVG(amount) AS avg_amt FROM "dataset_0" GROUP BY category ORDER BY category` against a warm workspace with 5 registered local Parquet views (1,000 rows each).

## Measured Results (`-benchtime=2s`)

| Benchmark | Mode | ns/op | p50 (ms) | p95 (ms) | B/op | allocs/op | Speedup (p50) |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `Select1` | Unpooled (`DisableSessionPool: true`) | 9,875,912 | 9.75 | 10.75 | 10,762 | 151 | 1.0x |
| `Select1` | Pooled (default) | 166,805 | 0.16 | 0.24 | 7,104 | 80 | **60.9x** (-98.4%) |
| `ParquetView` (5 views) | Unpooled (`DisableSessionPool: true`) | 12,837,614 | 12.78 | 13.51 | 18,714 | 346 | 1.0x |
| `ParquetView` (5 views) | Pooled (default) | 1,195,998 | 1.18 | 1.51 | 10,862 | 204 | **10.8x** (-90.8%) |

## Reproduction

Run from the repository root (`oss/`):

```bash
go test -bench=BenchmarkSessionPool -benchmem -benchtime=2s -run=^$ ./duckengine
```

To verify concurrency safety, invalidation, taint/eviction, and lock coordination under the race detector:

```bash
go test -race -count=1 ./duckengine/...
```
