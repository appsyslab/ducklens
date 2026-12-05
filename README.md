# DuckLens

**A visual way to run notebooks and queries using duckdb against your data.**

DuckLens is an open-source visual workbench powered by the native **DuckDB** engine and built with **Laravel for Go (`go.laravel.com`)**, **Inertia.js**, **React**, **TypeScript**, and **Tailwind CSS v4**.

## Screenshots

### Landing & Overview
![DuckLens Overview](docs/screenshots/home.png)

### SQL Workbench & Live Results
![DuckLens SQL Workbench](docs/screenshots/workbench.png)

### OpenTelemetry Observability & Python Venv Admin
![DuckLens Observability Admin](docs/screenshots/observability.png)

## Key Features

- **Local, ZIP & S3 Data Sources:** Mount local Parquet/CSV files via native Finder picker, drag-and-drop `.zip` archives with auto-extraction, or browse and query `s3://` buckets (AWS, Cloudflare R2, MinIO) with AES-256 encrypted secrets.
- **Databricks Unity Catalog:** Attach remote Unity Catalog Delta tables using DuckDB's `unity_catalog` and `delta` extensions, browse schemas/tables, and join them with local or S3 datasets.
- **SQL Workbench:** CodeMirror 6 editor with syntax highlighting, schema-aware column autocomplete, SQL formatting, Run Selection, instant query cancellation, and **CSV / JSON / Parquet** exports.
- **Visual `SUMMARIZE` Profiling:** One-click column statistics, null-% bars, numeric quartile distribution spark-bars, and configurable scan sampling (`100%`, `25%`, `10%`, `1%`).
- **Stateful Jupyter Notebooks (`.ipynb`):** Mix Markdown, DuckDB SQL, and persistent Python 3 cells (with `last_sql_rows` and `sources` bridged automatically), plus full `.ipynb` v4.5 import & export.
- **Workspaces & Live Dashboards:** Organize datasets, saved queries + result snapshots, visualizations, and notebooks per workspace, and refresh all dashboard charts live in one click.
- **Pluggable Storage Backends (`local` | `ducklake` | `memory`):** Ship one single binary that runs locally with per-workspace `.duckdb` files (with disk quotas, `Statfs` free-disk floor, and Workbench sidebar Storage Meter + **Compact** / **Reset DB** controls), scales to Cloud Run/Kubernetes with **DuckLake** (Postgres/SQLite metadata catalog + S3/R2/MinIO Parquet data and spill-only container disk), or runs statelessly in `memory` mode.
- **Observability & Governance:** Built-in OpenTelemetry tracing, structured `slog` logging, reusable `auth.Ability` policies, and an `/admin/observability` page for slow DuckDB queries, extension failures, Python kernel restarts, and venv package management.

---

## Local Install & Run

### Prerequisites

- **Go 1.27+** (with CGO enabled for native DuckDB)
- **Node.js 22+** and `npm`
- **Python 3** (optional, for Python notebook cells)

### 1. Configure `.env` with Interactive `setup` (Recommended)

Build the binary and run the interactive setup wizard for either `local` or `ducklake` mode—it prompts for storage settings, generates `APP_KEY`, writes `.env`, and runs database migrations:

```bash
go build -o app .

# Local mode (SQLite + per-workspace .duckdb files)
./app setup --mode=local

# Cloud / DuckLake mode (PostgreSQL catalog + S3/R2/MinIO Parquet storage)
./app setup --mode=ducklake
```

You can also run `setup` non-interactively in CI or provisioning scripts:

```bash
./app setup --mode=ducklake --non-interactive \
  --database-url="postgres://ducklens:secret@db.internal:5432/ducklens?sslmode=disable" \
  --ducklake-data-path="s3://my-bucket/ducklens" \
  --s3-region="us-east-1"
```

Alternatively, copy `.env.example` manually (`cp .env.example .env`) and run `./app key:generate`.

### 2. Build Frontend & Start

```bash
# Install frontend dependencies & build assets
npm install
npm run types:check && npm run build

# Start the server (default http://localhost:8002)
./app serve
```

### 3. Optional: Local Python Virtual Environment (for Notebook Imports)

DuckLens automatically detects a project-local `.venv/bin/python3` (or `DUCKLENS_PYTHON_BIN` / `$VIRTUAL_ENV`):

```bash
python3 -m venv .venv
.venv/bin/pip install requests duckdb pandas pyarrow
```

---

## Run with Docker

### Ready-Made Docker Compose Presets

Two presets are included under `deploy/` using the exact same single Docker image:

- **Local Mode (`deploy/local/`):** SQLite + persistent local `.duckdb` workspace volume with disk quota protection:
  ```bash
  docker compose -f deploy/local/docker-compose.local.yml up --build
  ```
- **DuckLake Mode (`deploy/ducklake/`):** PostgreSQL (reused as the DuckLake metadata catalog by default) + MinIO S3-compatible object storage + spill-only DuckLens container:
  ```bash
  docker compose -f deploy/ducklake/docker-compose.ducklake.yml up --build
  ```

### Standard Build & Run

```bash
docker build -t ducklens .
docker run -p 8002:8002 -v ducklens_storage:/app/storage ducklens
```

The container automatically generates and persists an `APP_KEY` in `/app/storage/.app_key` (for production, pass `-e APP_KEY=...` explicitly), runs migrations, exposes `/up` for health checks, and serves on port `8002`.

### Docker Build with Custom Python Packages & Nexus / Private PyPI

Bake approved packages from an internal Sonatype Nexus or JFrog Artifactory PyPI repository at image build time:

```bash
docker build \
  --build-arg DUCKLENS_PYTHON_PACKAGES="requests,duckdb,pandas,pyarrow" \
  --build-arg DUCKLENS_PIP_INDEX_URL="https://nexus.company.com/repository/pypi-group/simple" \
  --build-arg DUCKLENS_PIP_TRUSTED_HOST="nexus.company.com" \
  -t ducklens .
```

Pass runtime governance, admin, and OpenTelemetry variables when starting the container:

```bash
docker run -p 8002:8002 \
  -v ducklens_storage:/app/storage \
  -e APP_KEY="base64:YOUR_32_BYTE_KEY" \
  -e DUCKLENS_ADMIN_EMAILS="admin@company.com" \
  -e DUCKLENS_PYTHON_ALLOWED_PACKAGES="requests,duckdb,pandas,pyarrow,numpy" \
  -e DUCKLENS_PIP_INDEX_URL="https://nexus.company.com/repository/pypi-group/simple" \
  -e DUCKLENS_PIP_TRUSTED_HOST="nexus.company.com" \
  -e OTEL_SDK_DISABLED=false \
  -e OTEL_EXPORTER_OTLP_ENDPOINT="http://host.docker.internal:4318" \
  ducklens
```

---

## Configuration Reference

### Pluggable Storage Backend (`DUCKLENS_STORAGE_MODE`)

| Mode | Where Tables Live | Container Disk Protection | Best For |
| --- | --- | --- | --- |
| `local` *(default)* | `ws_<id>.duckdb` on local disk / volume | `DUCKDB_MAX_TEMP_SIZE` + `DUCKDB_MAX_WORKSPACE_MB` quota + `Statfs` free-disk floor + Workbench **Compact** / **Reset DB** | Laptop, single-node VPS, Fly volume |
| `ducklake` | Metadata in Postgres/SQLite + Parquet data in `s3://` (AWS/R2/MinIO) | Container disk is **spill-only**, hard-capped by `DUCKDB_MAX_TEMP_SIZE` | Cloud Run, Kubernetes, multi-instance SaaS |
| `memory` | In-memory only | Spill-only, hard-capped | CI tests, stateless demos |

> **Fail-fast boot validation:** When `DUCKLENS_STORAGE_MODE=ducklake`, DuckLens validates at startup that `DUCKLAKE_DATA_PATH` (`s3://...`) and `DUCKLAKE_CATALOG_URL` (or `DATABASE_URL`) are configured, failing immediately with a clear message instead of mid-query.

| Variable | Description | Default |
| --- | --- | --- |
| `DUCKLENS_STORAGE_MODE` | Active storage backend: `local`, `ducklake`, or `memory` | `local` |
| `DUCKDB_MEMORY_LIMIT` | DuckDB per-session memory cap (`SET memory_limit`) | `4GB` |
| `DUCKDB_TEMP_DIR` | Spill directory for out-of-core operations (`SET temp_directory`) | `storage/framework/duckdb_tmp` |
| `DUCKDB_MAX_TEMP_SIZE` | Hard cap on spill directory size (`SET max_temp_directory_size`) | `2GB` |
| `DUCKDB_WORKSPACES_DIR` | Directory holding per-workspace `ws_<id>.duckdb` files (`local` mode) | `storage/app/private/workspaces` |
| `DUCKDB_MAX_WORKSPACE_MB` | Per-workspace disk quota in MB (`local` mode; `0` = unlimited) | `1024` |
| `DUCKDB_MIN_FREE_DISK_MB` | Minimum free volume space floor in MB via `Statfs` (`local` mode; `0` = disabled) | `512` |
| `DUCKLAKE_DATA_PATH` | Object-store base URI for DuckLake Parquet tables, e.g. `s3://bucket/ducklens` (required in `ducklake` mode) | _(blank)_ |
| `DUCKLAKE_CATALOG_URL` | Optional DuckLake metadata catalog DB URL; defaults to `DATABASE_URL` when blank | _(uses `DATABASE_URL`)_ |
| `DUCKLAKE_S3_REGION` | S3 region for DuckLake object storage | _(blank)_ |
| `DUCKLAKE_S3_ENDPOINT` | Optional custom S3 endpoint (MinIO, Cloudflare R2, etc.) | _(blank)_ |
| `DUCKLAKE_S3_URL_STYLE` | S3 URL style: `path` or `vhost` | _(blank)_ |
| `DUCKLAKE_S3_ACCESS_KEY_ID` | Optional S3 access key ID (leave blank to use IAM / credential chain) | _(blank)_ |
| `DUCKLAKE_S3_SECRET_ACCESS_KEY` | Optional S3 secret access key | _(blank)_ |
| `DUCKLAKE_S3_USE_SSL` | Use HTTPS for DuckLake S3 endpoint (`false` for local HTTP MinIO) | `true` |

### Python Venv, Package Allowlist & Nexus / PyPI

Configure in `.env` or container environment variables. Admins can also inspect installed packages and install allowed packages directly from `/admin/observability`.

| Variable | Description | Default |
| --- | --- | --- |
| `DUCKLENS_ENABLE_PYTHON` | Enable or disable Python notebook cells | `true` |
| `DUCKLENS_PYTHON_BIN` | Explicit path to a Python 3 binary (auto-detects `.venv/bin/python3` if blank) | _(auto)_ |
| `DUCKLENS_PYTHON_PACKAGES` | Comma- or space-separated default package set | `requests,duckdb,pandas,pyarrow` |
| `DUCKLENS_PYTHON_ALLOWED_PACKAGES` | Optional allowlist restricting which packages `pip` may install (blank = unrestricted) | _(blank)_ |
| `DUCKLENS_PIP_INDEX_URL` | Custom PyPI / Nexus / Artifactory simple index URL (`--index-url`) | _(PyPI)_ |
| `DUCKLENS_PIP_EXTRA_INDEX_URL` | Optional additional index URL (`--extra-index-url`) | _(blank)_ |
| `DUCKLENS_PIP_TRUSTED_HOST` | Comma-separated trusted hosts for internal repos (`--trusted-host`) | _(blank)_ |
| `DUCKLENS_PIP_CERT` | Path to a corporate CA bundle PEM file (`--cert`) | _(system CA)_ |

### OpenTelemetry, Structured Logging & Admin Access

| Variable | Description | Default |
| --- | --- | --- |
| `DUCKLENS_ADMIN_EMAILS` | Comma-separated admin emails allowed to access `/admin/observability` (blank = any signed-in user) | _(blank)_ |
| `DUCKLENS_SLOW_QUERY_MS` | Threshold in milliseconds to flag and log slow DuckDB queries | `250` |
| `OTEL_SDK_DISABLED` | Set to `false` with an OTLP endpoint to export traces | `true` |
| `OTEL_SERVICE_NAME` | OpenTelemetry service name | `DuckLens` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Base OTLP HTTP endpoint (e.g. `http://localhost:4318` for Jaeger/Grafana) | _(blank)_ |
| `LOG_FORMAT` | Structured `slog` output format (`text` or `json` with `trace_id`/`span_id`) | `text` |
| `LOG_LEVEL` | Log level (`debug`, `info`, `warning`, `error`) | `info` |

---

## Development & Verification

```bash
# Regenerate TypeScript interfaces from Go models & inertia.Page structs
npm run types:gen   # or: go generate .

# Typecheck & build frontend
npm run types:check && npm run build

# Vet, run race-checked unit & feature tests, and build binary
go vet ./... && go test -race -v ./... && go build -o app .
```

## License

MIT License — see [LICENSE](LICENSE).
