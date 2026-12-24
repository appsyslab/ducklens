# DuckLens — Product Roadmap

**Repository:** `github.com/appsyslab/ducklens` (MIT License)  
**Releases:** [GitHub Releases](https://github.com/appsyslab/ducklens/releases)  
**Last Updated:** 2026-12-20

---

## Versioning & Release Model

DuckLens uses **Conventional Commits** for automated Semantic Versioning on every merge to `main` (via `.github/workflows/release.yml`):

- `fix:` / `perf:` / `refactor:` / `chore:` -> **patch** release (`vX.Y.Z+1`)
- `feat:` -> **minor** release (`vX.Y+1.0`)
- `BREAKING CHANGE:` or `<type>!:` -> **major** release (`vX+1.0.0`)

Because releases cut automatically on merge, this roadmap is organized by **feature track** rather than static version numbers. See [GitHub Releases](https://github.com/appsyslab/ducklens/releases) for exact release notes, cross-platform binaries, checksums, Homebrew formulas, and container tags (`ghcr.io/appsyslab/ducklens`).

---

## Guiding Principles
1. **Local-First Excellence:** Every feature in DuckLens works seamlessly on a single machine with zero external infrastructure dependencies.
2. **Secure by Default:** Local loopback binding by default, optional `DUCKLENS_MODE=shared` with DuckDB sandboxing, directory allow-lists, and controlled Python execution.
3. **Stable Module Contract:** Keep `duckengine`, `services`, and `bootstrap` extension hooks backward-compatible across minor releases so downstream Go extensions upgrade cleanly via `go get`.

---

## Track 1: Core Workbench & Local Storage Guardrails (Shipped)
- [x] SQL Workbench (CodeMirror 6, autocomplete, formatting, Run Selection, cancellation, CSV/JSON/Parquet export)
- [x] Local files, cross-platform folder picker, `.zip` upload/auto-extract, S3 browser & encrypted S3 profiles, Databricks Unity Catalog
- [x] One-click `SUMMARIZE` visual data profiler with sampling (`100%` / `25%` / `10%` / `1%`)
- [x] Workspaces, Saved Queries + Result Snapshots, Visualizations & Live Refresh Dashboards
- [x] Stateful Jupyter Notebooks (`.ipynb` v4.5 import/export, persistent Python 3 kernel, SQL-to-Python bridge)
- [x] OpenTelemetry tracing, `/admin/observability`, and Python venv / private PyPI / Nexus governance
- [x] Pluggable `StorageBackend` (`local` + `memory`), per-workspace `.duckdb` files, quotas, `Statfs` floor, Sidebar Storage Meter + **Compact** / **Reset DB**
- [x] Interactive `ducklens setup` CLI and `deploy/local/docker-compose.local.yml`
- [x] Extensible Go module (`github.com/appsyslab/ducklens`) + frontend extension slots

---

## Track 2: Query Profiler, Power Explorer & Engine Performance (Shipped)
*Focus: Make DuckLens the fastest visual debugger for DuckDB queries and complex schemas.*

- [x] **Visual Query Execution Profiler (`EXPLAIN ANALYZE`):**
  - "Run & Profile" toggle capturing DuckDB JSON profiling output.
  - Interactive physical operator DAG (`PARQUET_SCAN`, `HASH_JOIN`, `HASH_GROUP_BY`, etc.) color-coded by wall time and cardinality.
  - Bottleneck summary table (top operators, self/wall time, cardinality) and operator detail inspector.
- [x] **Virtualized Data Grid & Nested Cell Inspector:**
  - Row/column virtualization for 100k+ row result sets at 60 FPS.
  - Slide-over inspector drawer for `STRUCT`, `LIST`, `MAP`, and formatted `JSON` cells.
  - Push-down column sorting, quick filter bar, and copy-as-Markdown / copy-as-SQL-IN-list.
- [x] **Multi-Tab SQL Scratchpads:**
  - Open multiple SQL tabs simultaneously within a workspace with local autosave.
- [x] **Enhanced `SUMMARIZE` Visuals:**
  - Inline mini-histograms for numeric columns and top-K frequency bars for categorical columns.
  - Automatic data-quality callouts (100% null, high null %, constant value, high-cardinality key, and skew/outlier detection).
- [x] **Prepared DuckDB Session Pooling:**
  - Per-`(user, workspace)` prepared session pool with SHA-256 config fingerprinting, taint/eviction on error or cancellation, idle TTL reaper, LRU cap, and lock-safe storage maintenance (`benchmarks/session_pool/README.md`).

---

## Track 3: Format, Catalog & Visualization Expansion (Shipped)
*Focus: Broader local/lakehouse format coverage and richer visual exploration.*

- [x] **Expanded File & Table Formats:**
  - First-class support for **JSON / NDJSON**, **Excel (`.xlsx`)** via DuckDB `excel`, **Apache Iceberg**, and standalone **Delta Lake** paths (without requiring Unity Catalog).
  - Direct attach & schema browser for existing local `.duckdb` and `.sqlite` database files (read-only or read-write toggle).
- [x] **Workspace Table Catalog Browser:**
  - Dedicated sidebar section listing persistent tables/views created in `ws_<id>.duckdb` (via `CREATE TABLE`) with row counts, column types, and quick `Sample` / `Summarize` / `Drop` actions.
- [x] **Expanded Visualizations:**
  - Scatter plots, stacked bars, multi-series line charts, KPI stat cards, and PNG/SVG chart export.
  - Drag-and-drop dashboard grid layout and cross-filtering.
- [x] **SQL Snippets & Parameterized Queries:**
  - `{{param}}` template variables with inline UI input controls for reusable workspace queries and dashboards.

---

## Track 4: Distribution, Instant UX & Desktop App (In Progress)
*Focus: Single-binary distribution, container images, and zero-terminal onboarding.*

- [x] **Automated Cross-Platform Release CI:**
  - Standalone native CGO binaries with embedded Vite assets for macOS (`arm64`/`amd64`), Linux (`amd64`/`arm64`), and Windows (`amd64`) with SHA-256 `checksums.txt`.
  - Multi-arch Docker images (`linux/amd64`, `linux/arm64`) published to `ghcr.io/appsyslab/ducklens`.
  - Homebrew formula (`brew install appsyslab/tap/ducklens`) rendered and published on release.
- [ ] **Instant File Drop & Live Preview UX:**
  - Global Workbench drag-and-drop for `.parquet`, `.csv`, `.json`/`.ndjson`, `.xlsx`, `.duckdb`, and `.sqlite` files (auto-register source + run `LIMIT 1000` preview & `SUMMARIZE` in one step).
  - Optional "Instant Run" mode in the SQL editor for fast debounced execution on `LIMIT`-bounded exploratory queries.
- [ ] **Native Desktop Installers & Embedded Terminal:**
  - Single-click macOS (`.dmg` arm64/amd64), Linux (`.AppImage`/`.deb`), and Windows installers wrapping the standalone Go binary with auto-updates and OS file associations (`Open with DuckLens`).
  - Embedded DuckDB SQL / CLI terminal drawer inside the Workbench for power users.

---

## Track 5: Local AI Analyst, Data Quality, Git Workflows & Ecosystem (In Progress)
*Focus: Conversational local AI, data engineering workflows, version control, and community connectors.*

- [ ] **Conversational Local/BYOK AI Data Analyst:**
  - Schema-aware conversational mode supporting local **`llama.cpp`** / **Ollama** models or user-supplied BYOK API keys (strictly opt-in; zero telemetry and zero row-data egress by default).
  - Tool-calling agent loop (`describe_sources`, `summarize_source`, `run_sql`, `create_chart` via built-in `ChartRenderer`) plus one-click inline **"Fix with AI"** on SQL errors.
- [x] **Cross-Source Data Diff:**
  - Compare any two sources (local, S3, Unity Catalog, workspace table, or SQL) with schema/row/column diffs, sampling, and virtualized changed-row drill-down.
- [x] **ODCS Data Contracts & Drift Detection:**
  - Generate ODCS-compatible YAML contracts from `SUMMARIZE` profiles with re-runnable checks, violating row samples, and schema-drift detection.
- [x] **Git-Native Workspace Bundles & Headless CLI:**
  - Plain-file workspace layout (`ducklens.yaml`, `sources.yaml`, `queries/*.sql`, `notebooks/*.ipynb`, `charts/*.yaml`, `contracts/*.yaml`, `diffs/*.yaml`) with headless `open`, `run`, `check`, and `diff` CLI commands.
- [x] **Stable v1 Go Module Contract & Community Connectors:**
  - Stable v1 Go module API contract for `duckengine`, `services`, and `bootstrap` extension hooks.
  - Plugin guide & example repo for community storage/catalog adapters (PostgreSQL, MySQL, BigQuery, MotherDuck).
