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

- [x] **Expanded File & Table Formats:**
  - First-class support for **JSON / NDJSON**, **Excel (`.xlsx`)** via DuckDB `spatial`/`excel`, **Apache Iceberg**, and standalone **Delta Lake** paths (without requiring Unity Catalog).
  - Direct attach & schema browser for existing local `.duckdb` and `.sqlite` database files (read-only or read-write toggle).
- [x] **Workspace Table Catalog Browser:**
  - Dedicated sidebar section listing persistent tables/views created in `ws_<id>.duckdb` (via `CREATE TABLE`) with row counts, column types, and quick `Sample` / `Summarize` / `Drop` actions.
- [x] **Expanded Visualizations:**
  - Scatter plots, stacked bars, multi-series line charts, KPI stat cards, and PNG/SVG chart export.
  - Drag-and-drop dashboard grid layout and cross-filtering.
- [x] **SQL Snippets & Parameterized Queries:**
  - `{{param}}` template variables with inline UI input controls for reusable workspace queries and dashboards.

---

## Later — `v0.5.0` (Native Desktop App, Instant UX & Local AI Analyst)
*Focus: Zero-terminal onboarding, conversational local AI, and local-first productivity.*

- [ ] **Instant File Drop & Live Preview UX:**
  - Global Workbench drag-and-drop for `.parquet`, `.csv`, `.json`/`.ndjson`, `.xlsx`, `.duckdb`, and `.sqlite` files (auto-register source + run `LIMIT 1000` preview & `SUMMARIZE` in one step).
  - Optional "Instant Run" mode in the SQL editor for fast debounced execution on `LIMIT`-bounded exploratory queries.
- [ ] **Native Desktop Distribution & Embedded Terminal:**
  - Single-click macOS (`.dmg` arm64/amd64), Linux (`.AppImage`/`.deb`), and Windows installers (Tauri or native webview shell wrapping the Go binary) with auto-updates and OS file associations (`Open with DuckLens`).
  - Homebrew formula (`brew install appsyslab/tap/ducklens`).
  - Embedded DuckDB SQL / CLI terminal drawer inside the Workbench for power users.
- [ ] **Conversational Local/BYOK AI Data Analyst:**
  - Schema-aware conversational mode supporting local **`llama.cpp`** / **Ollama** models or user-supplied BYOK API keys (strictly opt-in; zero telemetry and zero row-data egress by default).
  - Tool-calling agent loop (`describe_sources`, `summarize_source`, `run_sql`, `create_chart` via built-in `ChartRenderer`) plus one-click inline **"Fix with AI"** on SQL errors.
- [ ] **Data Quality, Diff & Git-Native CLI Workflows:**
  - Cross-source **Data Diff** (local, S3, Unity Catalog, SQL) with schema/row/column diffs and virtualized drill-down.
  - Profile → **ODCS Data Contracts** with re-runnable checks, violating row samples, and schema-drift detection.
  - **Git-Native Workspace Bundles & Headless CLI** (`open`, `run`, `check`, `diff` with CI exit codes and JSON output).

---

## Long-Term — `v1.0.0` (Stability & Community Ecosystem)
- [ ] Stable v1 Go module API contract for `duckengine`, `services`, and `bootstrap` extension hooks.
- [ ] Plugin guide & example repo for community storage/catalog adapters (PostgreSQL, MySQL, BigQuery, MotherDuck).
- [ ] Automated cross-platform release CI (macOS/Linux/Windows binaries + multi-arch `linux/amd64,linux/arm64` Docker images).
