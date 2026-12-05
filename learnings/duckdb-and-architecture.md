# DuckDB, Unity Catalog & Python Kernel — Architecture Learnings

Engineering notes and edge cases encountered while embedding native DuckDB (`duckdb-go/v2`), Databricks Unity Catalog, and a persistent Python 3 kernel into **DuckLens**.

---

## 1. Native `duckdb-go/v2` Over Browser-Only DuckDB-WASM

Embedding `github.com/duckdb/duckdb-go/v2` (with CGO enabled on macOS arm64) solved four major blockers that browser-only WASM hits:
- **Local files & globs:** Direct OS path access (`data/**/*.parquet`) and native Finder integration.
- **S3 / R2 / MinIO:** Native `httpfs` with AWS credential chains and zero browser CORS restrictions.
- **Databricks Unity Catalog:** Native `unity_catalog` and `delta` extensions.
- **Memory:** Full host RAM and out-of-core disk spilling instead of a 2–4 GB WASM tab ceiling.

---

## 2. Per-Request Isolated DuckDB Sessions

Opening an in-memory DuckDB connection per request (`sql.Open("duckdb", "")`) takes only a couple milliseconds and provides strict multi-user isolation:
- User A's S3 secrets (`CREATE OR REPLACE SECRET`), Unity Catalog attachments (`ATTACH ...`), and registered SQL views never leak to User B.
- Query cancellation is handled cleanly via `context.WithCancel` tracked by `query_id` in a mutex-protected map.

---

## 3. Databricks Unity Catalog (`unity_catalog` + `delta`)

- Load both `delta` and `unity_catalog` extensions (falling back to `uc_catalog` on older DuckDB builds).
- Leave the Unity Catalog secret **unnamed** (`CREATE OR REPLACE SECRET (TYPE unity_catalog, TOKEN '...', ENDPOINT '...', AWS_REGION '...')`) to avoid hostname resolution quirks during `ATTACH`.
- Use strict error reporting when explicitly browsing/sampling a Unity Catalog connection, and non-strict attachment during general local SQL queries so an expired UC token never breaks local CSV/Parquet queries.

---

## 4. Persistent Python Kernel Subprocess

- **Line-buffered stdin:** Use `while True: raw = sys.stdin.readline(); if not raw: break` instead of `for raw in sys.stdin:` to avoid internal read-ahead buffering hangs over pipes.
- **Capture `cmd.Stderr`:** Always attach a `bytes.Buffer` to `cmd.Stderr` on the Go side so startup tracebacks or syntax errors surface immediately instead of a generic `EOF`.
- **StringIO API:** Use `out_buf.getvalue()` (Python), not `.String()` (Go).
- **SQL-to-Python Bridge:** Inject `sources` (alias → file path) and `last_sql_rows` (rows from the most recent SQL cell) into the persistent `ns` globals dict before `exec(...)`.

---

## 5. Native macOS Finder Picker Quirk

When invoking AppleScript (`osascript -e 'POSIX path of (choose file ...)'`), do **not** restrict by `of type {"parquet"}`. If no installed macOS app registers a Uniform Type Identifier (UTI) for `.parquet`, Finder greys out all `.parquet` files and makes them unselectable. Leaving `choose file` unrestricted allows selecting `.parquet`, `.csv`, `.tsv`, and `.csv.gz` cleanly.
