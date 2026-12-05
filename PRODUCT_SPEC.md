# Product Specification: DuckDB Query (Visual Frontend for DuckDB)

**Status:** Approved v1.1 (Laravel Go + Auth + Summarize-First MVP)  
**Last Updated:** 2026-12-03  
**Workspace:** `duckdb_query`

---

## 1. Executive Summary & Problem Statement

### Problem
Data engineers, analytics engineers, and data scientists increasingly rely on DuckDB to query local and cloud-hosted analytical files (Parquet, CSV, JSON) without spinning up a data warehouse. Today, most workflows happen via the DuckDB CLI or ad-hoc Python notebooks, which creates friction for everyday exploratory tasks:
- Inspecting wide schemas, nested types (`STRUCT`, `LIST`, `MAP`), and sample rows in a terminal is hard to read.
- Configuring S3 credentials, regions, and custom endpoints repeatedly in SQL scripts is error-prone.
- Profiling datasets (null rates, cardinality, distributions) and diagnosing slow queries (`EXPLAIN ANALYZE` / execution profiles) require manual queries and parsing dense text/JSON output.

### Vision
Build a **fast, local-first visual workbench for DuckDB** that lets users connect local paths and S3 URIs in seconds, browse sample data and column profiles without writing SQL, execute ad-hoc SQL with IDE-grade ergonomics, and visually inspect query execution profiles.

---

## 2. Target Users & Use Cases

| Persona | Primary Jobs-to-be-Done |
|---|---|
| **Data Engineer** | Inspect S3/local Parquet & CSV drops, verify schemas and Hive partitions, debug slow joins/aggregations via execution profiles, export filtered subsets. |
| **Analytics Engineer** | Prototype SQL transformations locally against production S3 exports before committing to dbt/SQL pipelines. |
| **Data Scientist / ML Engineer** | Quickly sample and profile large datasets (missing values, distributions, outliers) before loading into training pipelines. |

---

## 3. Product Scope & Core Features

### 3.1 Data Source Loading (Local & S3)

Users must be able to load, inspect, and alias data sources without writing boilerplate `read_parquet` / `read_csv` statements.

- **Supported Formats (MVP):**
  - **Parquet** (`.parquet`, single files, directories, and glob patterns such as `data/events/*.parquet` or `s3://bucket/year=2025/**/*.parquet`).
  - **CSV / TSV** (`.csv`, `.tsv`, `.csv.gz`, with configurable delimiter, header row, quote char, `ignore_errors`, and encoding).
  - **Extensible to (P1):** JSON / NDJSON, attached `.duckdb` database files, Iceberg / Delta Lake.
- **Local Paths:**
  - Paste a local file/directory/glob path or browse via a file picker.
  - Drag-and-drop local files onto the workspace to open immediately.
- **S3 Paths & S3-Compatible Storage:**
  - Support `s3://bucket/path/to/file.parquet` and glob paths.
  - **Connection / Credential Manager** backed by DuckDB's `CREATE SECRET`:
    - AWS default credential chain / named local profiles (`~/.aws/credentials`, SSO/STS).
    - Explicit Access Key ID, Secret Access Key, optional Session Token, and Region.
    - Anonymous / public bucket access.
    - Custom S3-compatible endpoints (MinIO, Cloudflare R2, GCS interop) with path-style URL toggle.
  - Optional S3 prefix browser (P1) to navigate buckets/folders visually.
- **Source Registration & Catalog Sidebar:**
  - Loading a path registers it as a named DuckDB `VIEW` (e.g., `CREATE OR REPLACE VIEW orders AS SELECT * FROM read_parquet(...)`) so users can reference it cleanly in SQL.
  - Sidebar displays registered sources with format badge, path tooltip, estimated row count (via fast Parquet metadata where available), and expandable column tree with DuckDB types.
  - Reader options drawer (e.g., toggle `hive_partitioning`, `union_by_name`, `filename`, CSV delimiter/header) with live preview.

### 3.2 Sample Data Explorer

Clicking any loaded source opens a **Source View** with instant sample data—no SQL required.

- **Instant Preview:** Fetches the first page of rows (e.g., `LIMIT 100`, paginated on demand) without scanning the entire file when possible.
- **Schema Tab:** Displays column name, DuckDB data type, nullability, and (for Parquet) physical storage type / compression / row-group metadata (`parquet_metadata()`).
- **Sample Grid:**
  - High-performance virtualized data grid with sticky headers, resizable columns, and type badges.
  - Type-aware rendering: right-aligned numbers, formatted timestamps, distinct styling for `NULL` vs empty string, truncated long text.
  - **Cell Inspector Drawer:** Clicking any cell opens a formatted viewer for `JSON`, `STRUCT`, `LIST`, `MAP`, or long strings.
  - Quick column sorting, search/filter bar (pushed down to DuckDB SQL), column visibility picker, and copy cell/row.

### 3.3 Data Profiling (Column & Dataset Profile)

Users can profile any loaded data source or SQL query result with one click.

- **Summary Statistics (`SUMMARIZE`):**
  - Per-column metrics: `type`, `null_percentage`, `approx_unique` (cardinality), `min`, `max`, `avg`, `std`, `q25`, `q50` (median), `q75`, and total row count.
- **Visual Distributions (P1):**
  - Inline mini-histograms for numeric/date columns and top-K frequency bars for categorical/string columns.
  - Visual null-rate progress bars and anomaly callouts (e.g., 100% null, constant column, high cardinality).
- **Remote / Large File Guardrails:**
  - Profiling an S3 dataset displays an estimated scan scope and offers a **Sampled Profile** mode (e.g., `USING SAMPLE 10%` or first `100,000` rows) vs **Full Profile** to avoid unintended S3 egress or long wait times.

### 3.4 SQL Workbench

A focused, multi-tab SQL editor tailored for DuckDB SQL.

- **Editor Capabilities:**
  - Multi-tab SQL scratchpads with DuckDB SQL syntax highlighting.
  - Schema-aware autocomplete (registered views, tables, columns, DuckDB built-in functions, and snippets).
  - Keyboard shortcuts: `Cmd/Ctrl + Enter` (run current statement or selection), `Cmd/Ctrl + Shift + F` (format SQL), `Esc` / Cancel button to interrupt running queries.
  - Quick action from any sidebar source: *"Generate `SELECT` query"*, *"Copy `read_parquet(...)` path"*.
- **Execution & Results:**
  - Real-time execution timer, status indicator, and cancellable execution (`duckdb_interrupt`).
  - Result metadata bar: total rows returned, elapsed time, and memory/bytes scanned summary.
  - Virtualized results grid with pagination/streaming so large results never freeze the browser.
  - **Export:** Export current query result to **CSV**, **Parquet**, **JSON**, or copy to clipboard.
- **History & Saved Queries (P1):**
  - Persistent local query history (timestamp, SQL, duration, row count, error message) with full-text search.
  - Bookmarkable saved queries.

### 3.5 Query Execution Profiler *(Phase 2 Roadmap)*

*(Deferred from MVP so Phase 1 focuses on Data Profiling via `SUMMARIZE`.)*

Visualizes DuckDB's internal query execution profile (`PRAGMA enable_profiling = 'json'` / `EXPLAIN ANALYZE`) so users can understand *why* a query is fast or slow.

- **Profile Toggle:** Users can run any query with **"Run & Profile"** (or enable profiling by default in a session).
- **Summary Header:** Total wall time, CPU time, peak memory/buffer usage, total rows scanned, and bytes read (local vs remote S3 requests).
- **Visual Execution Tree (DAG / Operator Graph):**
  - Interactive node-link tree of physical DuckDB operators (`PARQUET_SCAN`, `CSV_SCAN`, `FILTER`, `HASH_JOIN`, `HASH_GROUP_BY`, `ORDER_BY`, `PROJECTION`).
  - Each node shows operator name, % of total execution time (color-coded heat scale), actual rows emitted (cardinality), and wall/CPU time.
  - Clicking a node opens an **Operator Detail Panel** with extra info (join conditions, filter expressions, projections, pushed-down filters, file/row-group pruning stats).
- **Bottleneck Table / Timeline View:**
  - Sortable flat table of operators ranked by execution time and cardinality for quick bottleneck identification.
  - Raw JSON / `EXPLAIN ANALYZE` text toggle for power users who want to copy-paste into issues or docs.

---

## 4. User Interface & Layout

A clean, IDE-style 3-pane layout with Light and Dark themes:

```
┌─────────────────────────────────────────────────────────────────────────┐
│ Top Bar: Logo | Active Connection / S3 Profiles | Settings | Theme      │
├───────────────────┬─────────────────────────────────────────────────────┤
│ Left Sidebar      │ Main Workspace (Tabbed)                             │
│                   │ ┌─────────────────────────────────────────────────┐ │
│ [+ Add Source]    │ │ [orders.parquet] [Query 1 *] [+]                │ │
│                   │ ├─────────────────────────────────────────────────┤ │
│ DATA SOURCES      │ │ SQL Editor (or Source Preview Header)           │ │
│ ▸ Local           │ │   SELECT region, sum(amount) ...                │ │
│   • sales.csv     │ │   [▶ Run] [⚡ Run & Profile] [■ Cancel]         │ │
│ ▸ S3 (prod-aws)   │ ├─────────────────────────────────────────────────┤ │
│   • events/*.parq │ │ Bottom Output Pane (Resizable)                  │ │
│                   │ │ [Results (1,240)] [Data Profile] [Query Profile]│ │
│ SAVED QUERIES     │ │ ┌─────────────────────────────────────────────┐ │ │
│ • Daily revenue   │ │ │ Virtualized Grid / Summary / Operator Tree  │ │ │
│                   │ │ └─────────────────────────────────────────────┘ │ │
│ HISTORY           │ └─────────────────────────────────────────────────┘ │
└───────────────────┴─────────────────────────────────────────────────────┘
```

*(Contextual Right Drawer slides open when inspecting a nested cell, configuring S3 credentials, or clicking an operator node in the Query Profile.)*

---

## 5. System Architecture

### Why Local Backend + Web UI (Not Pure DuckDB-WASM)

While DuckDB-WASM runs in-browser, it has critical limitations for this product's requirements:
1. **Local Filesystem & Globs:** Browsers cannot arbitrarily read local directory paths or glob patterns (`data/**/*.parquet`).
2. **S3 Access & Credentials:** Browser fetches hit S3 CORS restrictions and cannot read `~/.aws/credentials` or AWS SSO profiles.
3. **Memory & Threading:** WASM is capped at ~2–4 GB RAM and cannot spill to disk or leverage full native multi-core I/O.

Therefore, the recommended architecture is a **local-first client-server architecture** (launched via a single CLI command or later wrapped in Tauri for a native desktop app):

```mermaid
flowchart LR
    subgraph Browser["Frontend (React + TypeScript + Vite)"]
        UI["Workbench UI\n(Editor, Grid, Profiler)"]
    end

    subgraph LocalServer["Local Backend (127.0.0.1)"]
        API["HTTP / WebSocket API"]
        QM["Query Manager\n(Cancel, Pagination, Profiling)"]
        SM["Secret & Catalog Manager"]
        DDB["Native DuckDB Engine\n(httpfs, aws, parquet)"]
    end

    subgraph Storage["Data Sources"]
        FS["Local Filesystem\n(CSV, Parquet, Globs)"]
        S3["Amazon S3 / R2 / MinIO\n(s3://...)"]
    end

    UI <-->|"REST + Streaming JSON/Arrow"| API
    API --> QM
    API --> SM
    QM --> DDB
    SM --> DDB
    DDB --> FS
    DDB --> S3
```

### Recommended Tech Stack (Approved)
- **Backend:** Go 1.27 + **Laravel for Go (`go.laravel.com v0.2.0`)** with SQLite (pure Go via `modernc.org/sqlite`) for application state (users, sessions, saved data sources, S3 profiles, query history) and native **DuckDB Go (`github.com/duckdb/duckdb-go/v2`)** for analytical queries, local/S3 file reading (`httpfs`, `aws`), and `SUMMARIZE` profiling.
- **Authentication:** Laravel for Go built-in session authentication (`auth.Session[models.User]`, `auth.Authenticate`, `auth.RedirectIfAuthenticated`) with Register, Login, and Logout flows, scoping all data sources, S3 connection profiles, and query history per authenticated user.
- **Frontend:** Inertia.js v3 (`@inertiajs/react`) + React + TypeScript + Tailwind CSS v4 + Vite Plus (`vp`).
- **SQL Editor & Data Grid:** Fast keyboard-driven SQL editor with `Cmd/Ctrl + Enter` execution and responsive results/profile tables with type-aware formatting and nested value inspection.

### Key API Contracts (Draft)
- `POST /api/sources` — Register a local or S3 path with format options; returns inferred schema, view name, and metadata.
- `GET /api/sources/:id/sample?limit=100&offset=0&sort=...` — Paginated sample data fetch.
- `POST /api/sources/:id/profile` — Run `SUMMARIZE` (with optional sampling) and return column stats + histogram bins.
- `POST /api/queries/execute` — Execute SQL (with `profile: true|false`, `limit`, `offset`); returns `queryId`, columns, rows, timing, and optional JSON execution profile.
- `POST /api/queries/:queryId/cancel` — Interrupt an active DuckDB query.
- `POST /api/queries/:queryId/export` — Stream query results as CSV, Parquet, or JSON.
- `POST /api/secrets/s3` — Configure DuckDB S3 secret (`CREATE OR REPLACE SECRET ...`) in-memory/session without echoing secret keys back to the client.

---

## 6. Security, Privacy & Guardrails

1. **Localhost Binding:** Backend binds strictly to `127.0.0.1` by default (never `0.0.0.0` unless explicitly opted in with token auth).
2. **Secret Hygiene:** S3 access keys and session tokens are passed directly to DuckDB's `CREATE SECRET` (or read via AWS credential chain) and are **never** written to query history, logs, or returned in API responses.
3. **Result Size Guardrails:** Queries executed from the editor default to paginated/chunked retrieval (e.g., streaming first 1,000 rows to the UI with on-demand paging) so an accidental `SELECT *` on a 50M-row table cannot OOM the browser tab.
4. **S3 Scan Awareness:** Before running full `SUMMARIZE` or `COUNT(*)` on remote `s3://` paths, the UI surfaces a clear action choice between sampled vs. full scan.
5. **Cancellation:** Every long-running query or profile request must be cleanly cancellable via DuckDB's interrupt mechanism.

---

## 7. Non-Functional Requirements

| Dimension | Target |
|---|---|
| **Startup Time** | < 2 seconds from CLI launch to ready UI in browser |
| **Grid Performance** | 60 FPS scrolling for 100k+ rows and 100+ columns via virtualization |
| **Memory Safety** | Configurable DuckDB `memory_limit` and `temp_directory` for out-of-core spilling |
| **DuckDB Extensions** | Auto-install and load `httpfs` and `aws` on demand with clear error feedback if offline |
| **Cross-Platform** | macOS (Apple Silicon & Intel), Linux, Windows |

---

## 8. Phased Roadmap

### Phase 1 — MVP (Core Workbench + Auth + Summarize)
- [ ] Laravel for Go (`go.laravel.com`) backend + Inertia React/TypeScript/Tailwind frontend.
- [ ] Session-based Authentication (Register, Login, Logout) with per-user data isolation.
- [ ] Load local and `s3://` CSV & Parquet files (single file & globs) with reader options.
- [ ] S3 credential configuration (AWS profile / credential chain, explicit keys, custom endpoint, anonymous).
- [ ] Source explorer sidebar with schema inspection and instant Sample Data viewer.
- [ ] SQL editor with Run (`Cmd/Ctrl + Enter`), execution timing, and paginated results grid.
- [ ] **Data Profile (`SUMMARIZE`)** tab for any data source or SQL query result (with sampled/full toggle).
- [ ] Export query results to CSV or JSON.

### Phase 2 — Query Execution Profiler & Power Features (Roadmap)
- [ ] **Query Execution Profile** (`EXPLAIN ANALYZE` / JSON profiler visual operator DAG + bottleneck table).
- [ ] Schema-aware SQL autocomplete and SQL formatting.
- [ ] Persistent query history & saved query bookmarks.
- [ ] Inline column histograms & top-K bar charts in Data Profile.
- [ ] Nested cell inspector (`STRUCT`, `LIST`, `MAP`, `JSON`).
- [ ] S3 bucket/prefix visual file browser.
- [ ] Query profile comparison (diff two runs side-by-side).

### Phase 3 — Ecosystem & Packaging
- [ ] Attach and browse `.duckdb` database files, JSON/NDJSON, Iceberg, and Delta Lake.
- [ ] Quick visualizations (bar, line, scatter plots) directly on query results.
- [ ] Native desktop app bundle via Tauri (zero CLI setup).

---

## 9. Success Metrics

- **Time to First Insight:** < 30 seconds from launching the app to viewing sample rows and schema of a local or S3 Parquet file.
- **Query Cancellation Reliability:** 100% of long-running queries interrupt cleanly within < 1 second without crashing the backend process.
- **UI Responsiveness:** No main-thread freezes (> 50ms) when rendering 10k-row result sets or 50-node execution profile trees.

---

## 10. Open Questions & Decisions Needed

1. **Backend Stack Preference:** Do you prefer **Node.js / TypeScript** (`@duckdb/node-api` — unified TS stack) or **Python / FastAPI** (`duckdb` — familiar to data teams)?
2. **Distribution Format:** Should Phase 1 target a **CLI-launched local web app** (e.g., `duckdb-query` opens `http://localhost:3000`) or a **native desktop app** (Tauri / Electron) from day one?
3. **S3 Auth Priority:** Which S3 auth method do you use most—local `~/.aws/credentials` / SSO profiles, explicit access keys, or S3-compatible endpoints (MinIO/R2)?
4. **Scope of "Profile":** This spec covers both **Data Profiling** (`SUMMARIZE` + distributions) and **Query Execution Profiling** (`EXPLAIN ANALYZE` operator tree). Would you like to prioritize one over the other for MVP, or ship both together?
