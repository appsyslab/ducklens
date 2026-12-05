# DuckLens (OSS) — Product Specification

**Version:** 2.0 (Open-Core Local-First Edition — `v0.2.0`)  
**Repository:** `github.com/appsyslab/ducklens` (MIT License)  
**Companion SaaS Repo:** `github.com/appsyslab/ducklens-cloud` (Private)  
**Last Updated:** 2026-12-04

---

## 1. Executive Summary & Positioning

**DuckLens** is an open-source, local-first visual workbench for **DuckDB**—built to run SQL queries, visual data profiling (`SUMMARIZE`), stateful Jupyter notebooks (`.ipynb`), and live dashboards against local files, ZIP archives, S3-compatible object storage, and Databricks Unity Catalog tables without spinning up a data warehouse.

### Open-Core Boundary
DuckLens follows the **Open-Core Go Module** architecture:
- **`ducklens` (this repo, MIT):** Single binary optimized for laptops, single-node VPSs, and local data teams. Ships with `local` (per-workspace `.duckdb` files with disk guardrails) and `memory` storage backends, plus clean Go and UI extension hooks.
- **`ducklens-cloud` (companion repo):** Imports `github.com/appsyslab/ducklens` as a versioned Go module and adds distributed **DuckLake** storage (PostgreSQL + S3/R2/MinIO), multi-tenant Organizations, RBAC, SSO, billing, and isolated cloud Python sandboxes—without forking core Workbench or DuckDB code.

---

## 2. Target Personas & Jobs-to-be-Done

| Persona | Primary Jobs-to-be-Done |
|---|---|
| **Data Engineer** | Inspect local and S3 Parquet/CSV drops, validate schemas and Hive partitions, join local files with Databricks Unity Catalog Delta tables, and export filtered subsets to CSV/JSON/Parquet. |
| **Analytics Engineer** | Prototype DuckDB SQL transformations locally, save reusable queries with result snapshots, and build interactive workspace dashboards. |
| **Data Scientist / ML Engineer** | Run one-click `SUMMARIZE` profiling with configurable sampling, combine DuckDB SQL cells with persistent Python 3 notebook cells (`pandas`/`pyarrow`/`duckdb`), and import/export standard `.ipynb` v4.5 notebooks. |
| **Platform / SecOps Admin** | Monitor slow DuckDB queries and extension errors via OpenTelemetry + `/admin/observability`, enforce directory allowlists (`DUCKLENS_ALLOWED_DIRS`), and govern Python packages via private PyPI/Nexus allowlists. |

---

## 3. Implemented Product Capabilities (`v0.2.0`)

### 3.1 Data Sources & Catalog Connectivity
- **Local Files, Folders & Globs:** Cross-platform native file and folder picker (`/local-files/pick` on macOS, Linux, and Windows) with a server-side headless directory browser fallback (`/local-files/browse`) and path/glob input for Parquet and CSV files with reader options (`delimiter`, `header`, `ignore_errors`, `hive_partitioning`, `union_by_name`).
- **ZIP Auto-Extraction:** Drag-and-drop `.zip` upload (`/sources/upload-zip`, 128 MiB cap) that extracts CSV/Parquet files into managed workspace storage and registers them automatically.
- **S3 & S3-Compatible Storage:** Visual S3 prefix browser (`/s3/browse`) and encrypted S3 profiles (`/s3-profiles`) supporting AWS credential chain/profiles, explicit keys + session tokens, anonymous access, and custom endpoints (Cloudflare R2, MinIO, GCS interop) with `vhost`/`path` URL style.
- **Databricks Unity Catalog:** Encrypted UC connection manager (`/uc-connections`) loading DuckDB `delta` + `unity_catalog` (with `uc_catalog` fallback) to browse schemas/tables, sample rows, run `SUMMARIZE`, and join Delta tables directly in SQL.
- **Ephemeral Source Views:** Registered data sources are mounted as `CREATE OR REPLACE TEMP VIEW` per session so transient views never bloat persistent workspace `.duckdb` files.

### 3.2 SQL Workbench & Data Exploration
- **IDE-Grade SQL Editor:** CodeMirror 6 (`SqlEditor.tsx`) with DuckDB SQL syntax highlighting, schema-aware column autocomplete (`/schema`), SQL formatting (`formatSql.ts`), Run Selection, `Cmd/Ctrl + Enter` execution, and instant query cancellation (`/queries/cancel`).
- **Sample Data & Results Grid:** Paginated sample viewer (`/sources/{source}/sample`) and type-aware results grid (`DataGrid.tsx`).
- **One-Click `SUMMARIZE` Profiling:** Visual column statistics (`SummarizeView.tsx`) for both sources (`/sources/{source}/summarize`) and arbitrary SQL queries (`/queries/summarize`) with null-% bars, numeric quartile spark-bars, and configurable scan sampling (`100%`, `25%`, `10%`, `1%`).
- **Multi-Format Exports:** Stream SQL query results to **CSV**, **JSON**, or **Parquet** (`/queries/export`).

### 3.3 Workspaces, Saved Assets, Visualizations & Notebooks
- **Workspaces:** Multi-workspace organization per user (`/workspaces`) with isolated datasets, query history, saved queries, visualizations, notebooks, and dedicated persistent `.duckdb` files.
- **Saved Queries & Snapshots:** Bookmark SQL queries alongside truncated result snapshots (`/workspaces/{workspace}/saved-queries`).
- **Visualizations & Live Dashboards:** Bar, line, and area charts (`ChartView.tsx`, `DashboardView.tsx`) saved per workspace with one-click live SQL refresh (`/workspaces/{workspace}/dashboard/refresh`).
- **Stateful Jupyter Notebooks (`.ipynb`):** Mix Markdown, DuckDB SQL, and persistent Python 3 cells (`NotebookView.tsx`, `pykernel/`) with `last_sql_rows` and `sources` bridged automatically, kernel restart (`/notebooks/restart-kernel`), and full `.ipynb` v4.5 import/export (`/notebooks/{notebook}/export`).

### 3.4 Local Storage Guardrails & Maintenance (`v0.2.0`)
- **Pluggable `StorageBackend` (`duckengine/storage.go`):**
  - `local` *(default)*: Attaches `ws_<id>.duckdb` per workspace with per-workspace mutex serialization (`-race` safe), `max_temp_directory_size` spill cap, `DUCKDB_MAX_WORKSPACE_MB` quota enforcement, and `Statfs` free-disk floor (`DUCKDB_MIN_FREE_DISK_MB`).
  - `memory`: Pure in-memory ephemeral sessions with spill cap (ideal for CI and stateless demos).
- **Workbench Sidebar Storage Meter:** Real-time quota progress bar, volume free space readout, **Compact** (`FORCE CHECKPOINT` / `VACUUM`), and **Reset DB** controls backed by `/workspaces/{workspace}/storage{,/compact,/reset}`.
- **Interactive Setup CLI:** `./app setup --mode=local` (interactive or `--non-interactive`) generates `APP_KEY`, validates storage config, writes `.env` (`0600`), and runs migrations.

### 3.5 Observability, Governance & Security
- **OpenTelemetry & Structured Logging:** Built-in OTel tracing spans (`duckdb.query`, `duckdb.summarize`, `duckdb.extension.load`), slow-query threshold (`DUCKLENS_SLOW_QUERY_MS`), and `slog` text/JSON logging (`telemetry/recorder.go`).
- **Admin Observability Console (`/admin/observability`):** Live telemetry snapshot, slow-query log, extension error tracking, Python kernel restart metrics, and governed Python package inspection/installation (`/admin/python/packages`, `/admin/python/install`).
- **Security Controls:** Session authentication (`go.laravel.com/auth`), reusable authorization policies (`policies/`), AES-256 encryption at rest for S3/UC credentials (`go.laravel.com/crypt`), optional filesystem allowlist (`DUCKLENS_ALLOWED_DIRS`), and private PyPI/Nexus allowlist (`DUCKLENS_PYTHON_ALLOWED_PACKAGES`, `DUCKLENS_PIP_*`).

---

## 4. System Architecture & Open-Core Extension Contract

### Tech Stack
- **Backend:** Go 1.27 + **Laravel for Go (`go.laravel.com v0.2.0`)** + native CGO **DuckDB (`github.com/duckdb/duckdb-go/v2`)** + SQLite (`modernc.org/sqlite`) / PostgreSQL (`pgx/v5`).
- **Frontend:** Inertia.js (`@inertiajs/react`) + React + TypeScript + Tailwind CSS v4 + Vite + CodeMirror 6.
- **Type Safety:** Go-to-TypeScript contract generator (`cmd/typegen`, `go generate .`) outputting `resources/js/types.generated.ts`.

### Extension Points for `ducklens-cloud` & Custom Builds
1. **Storage Registry:** `duckengine.RegisterStorageBackend(mode, factory)` + `services.RegisterStorageEnvParser(mode, parser)` allow external modules to register new storage backends (e.g. `ducklake`) with fail-fast startup validation.
2. **Engine Helpers:** `Engine.EnsureExtension(ctx, conn, ext)` and `duckengine.QuoteLiteral(s)` are exported for external backend implementations.
3. **Laravel Package Composition:** `bootstrap.Options(packages ...laravel.Package)` accepts external `laravel.Package` values that register additional routes, middleware, migrations, commands, and services.
4. **Option A Frontend Slots:** `bootstrap.RegisterSharedProps(fn)` merges optional `cloud` Inertia props (`org_name`, `plan`, `team_url`, `billing_url`, `storage_banner`) rendered seamlessly by `Workbench.tsx` when present and completely hidden in OSS.

---

## 5. Data Model Summary

| Table / Model | Purpose |
|---|---|
| `users` | Authenticated user accounts |
| `workspaces` | Isolated analytical workspaces per user (`ws_<id>.duckdb` in `local` mode) |
| `data_sources` | Registered local/ZIP/S3 Parquet & CSV views and reader options |
| `s3_profiles` | Encrypted S3/R2/MinIO credential profiles |
| `uc_connections` | Encrypted Databricks Unity Catalog endpoints & tokens |
| `saved_queries` | Bookmarked SQL statements + optional JSON result snapshots |
| `visualizations` | Saved bar/line/area chart definitions & cached data points |
| `notebooks` | `.ipynb`-compatible Markdown/SQL/Python notebook documents |
| `query_histories` | Per-workspace SQL execution log (status, duration, row count, errors) |

---

## 6. Non-Functional Requirements

| Dimension | Target |
|---|---|
| **Startup Time** | < 2 seconds from `./app serve` to healthy `/up` |
| **Concurrency Safety** | 100% `-race` clean across DuckDB sessions, workspace compaction/reset, and Python kernels |
| **Container Disk Safety** | Hard-capped spill via `DUCKDB_MAX_TEMP_SIZE`, per-workspace quota via `DUCKDB_MAX_WORKSPACE_MB`, and `Statfs` volume floor |
| **Packaging** | Single native Go+CGO binary + Docker image (`Dockerfile` + `deploy/local/docker-compose.local.yml`) |
