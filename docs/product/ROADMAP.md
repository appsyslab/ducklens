# DuckLens (OSS) — Product Roadmap

**Repository:** `github.com/appsyslab/ducklens` (MIT License)  
**Current Release:** `v0.2.0`  
**Last Updated:** 2026-12-11

---

## Guiding Principles
1. **Local-First Excellence:** Every feature in OSS `ducklens` must work seamlessly on a single machine with zero external infrastructure dependencies.
2. **Clean Open-Core Boundary:** Single-user/local workflows, DuckDB ergonomics, file/catalog connectors, and desktop packaging live in `ducklens`. Distributed multi-node storage (`DuckLake`), multi-tenant organizations, RBAC, SSO, and billing live in `ducklens-cloud`.
3. **Stable Module Contract:** Keep `duckengine`, `services`, and `bootstrap` extension hooks backward-compatible across minor releases so `ducklens-cloud` upgrades cleanly via `go get`.

---

## Shipped — `v0.2.0` (Foundation & Local Storage Guardrails)
- [x] SQL Workbench (CodeMirror 6, autocomplete, formatting, Run Selection, cancellation, CSV/JSON/Parquet export)
- [x] Local files, macOS Finder picker, `.zip` upload/auto-extract, S3 browser & encrypted S3 profiles, Databricks Unity Catalog
- [x] One-click `SUMMARIZE` visual data profiler with sampling (`100%` / `25%` / `10%` / `1%`)
- [x] Workspaces, Saved Queries + Result Snapshots, Visualizations & Live Refresh Dashboards
- [x] Stateful Jupyter Notebooks (`.ipynb` v4.5 import/export, persistent Python 3 kernel, SQL-to-Python bridge)
- [x] OpenTelemetry tracing, `/admin/observability`, and Python venv / private PyPI / Nexus governance
- [x] Pluggable `StorageBackend` (`local` + `memory`), per-workspace `.duckdb` files, quotas, `Statfs` floor, Sidebar Storage Meter + **Compact** / **Reset DB**
- [x] Interactive `./app setup` CLI and `deploy/local/docker-compose.local.yml`
- [x] Open-Core Go module (`github.com/appsyslab/ducklens`) + Option A frontend extension slots

---

## Near-Term — `v0.3.0` (Query Profiler & Power Explorer)
*Focus: Make DuckLens the fastest visual debugger for DuckDB queries and complex schemas.*

- [x] **Visual Query Execution Profiler (`EXPLAIN ANALYZE`):**
  - "Run & Profile" toggle capturing DuckDB JSON profiling output.
  - Interactive physical operator DAG (`PARQUET_SCAN`, `HASH_JOIN`, `HASH_GROUP_BY`, etc.) color-coded by wall time and cardinality.
  - Bottleneck summary table (top operators, self/wall time, cardinality) and operator detail inspector.
- [x] **Virtualized Data Grid & Nested Cell Inspector:**
  - True row/column virtualization for 100k+ row result sets at 60 FPS.
  - Slide-over inspector drawer for `STRUCT`, `LIST`, `MAP`, and formatted `JSON` cells.
  - Push-down column sorting, quick filter bar, and copy-as-Markdown / copy-as-SQL-IN-list.
- [x] **Multi-Tab SQL Scratchpads:**
  - Open multiple SQL tabs simultaneously within a workspace with local autosave.
- [x] **Enhanced `SUMMARIZE` Visuals:**
  - Inline mini-histograms for numeric columns and top-K frequency bars for categorical columns.
  - Automatic data-quality callouts (100% null, high null %, constant value, high-cardinality key, and skew/outlier detection).

---

## Mid-Term — `v0.4.0` (Format, Catalog & Chart Expansion)
*Focus: Broader local/lakehouse format coverage and richer visual exploration.*

- [ ] **Expanded File & Table Formats:**
  - First-class support for **JSON / NDJSON**, **Excel (`.xlsx`)** via DuckDB `spatial`/`excel`, **Apache Iceberg**, and standalone **Delta Lake** paths (without requiring Unity Catalog).
  - Direct attach & schema browser for existing local `.duckdb` and `.sqlite` database files (read-only or read-write toggle).
- [x] **Workspace Table Catalog Browser:**
  - Dedicated sidebar section listing persistent tables/views created in `ws_<id>.duckdb` (via `CREATE TABLE`) with row counts, column types, and quick `Sample` / `Summarize` / `Drop` actions.
- [ ] **Expanded Visualizations:**
  - Scatter plots, stacked bars, multi-series line charts, KPI stat cards, and PNG/SVG chart export.
  - Drag-and-drop dashboard grid layout and cross-filtering.
- [x] **SQL Snippets & Parameterized Queries:**
  - `{{param}}` template variables with inline UI input controls for reusable workspace queries and dashboards.

---

## Later — `v0.5.0` (Native Desktop App & Local AI Assistance)
*Focus: Zero-terminal onboarding and local-first productivity.*

- [ ] **Native Desktop Distribution:**
  - Single-click macOS (`.dmg` arm64/amd64), Linux (`.AppImage`/`.deb`), and Windows installers (Tauri or native webview shell wrapping the Go binary) with auto-updates.
  - Homebrew formula (`brew install appsyslab/tap/ducklens`).
- [ ] **Optional Local/BYOK AI SQL Assistant:**
  - Schema-aware natural-language-to-DuckDB-SQL and error-fix suggestions supporting local Ollama models or user-supplied API keys (strictly opt-in; zero telemetry by default).
- [ ] **Git-Friendly Workspace Export:**
  - Export/import a workspace bundle (SQL queries, notebooks, chart configs, source definitions) as plain YAML/SQL/`.ipynb` files for version control.

---

## Long-Term — `v1.0.0` (Stability & Community Ecosystem)
- [ ] Stable v1 Go module API contract for `duckengine`, `services`, and `bootstrap` extension hooks.
- [ ] Plugin guide & example repo for community storage/catalog adapters (PostgreSQL, MySQL, BigQuery, MotherDuck).
- [ ] Automated cross-platform release CI (macOS/Linux/Windows binaries + multi-arch `linux/amd64,linux/arm64` Docker images).
