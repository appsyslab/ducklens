# DuckLens

**A visual way to run notebooks and queries using duckdb against your data.**

DuckLens is an open-source visual workbench powered by the native **DuckDB** engine and built with **Laravel for Go (`go.laravel.com`)**, **Inertia.js**, **React**, **TypeScript**, and **Tailwind CSS v4**.

> **Security Warning:** Do not expose DuckLens to untrusted networks. By default, `DUCKLENS_MODE=local` binds strictly to `127.0.0.1` for single-user use. For container or private team deployments, use `DUCKLENS_MODE=shared` (see [SECURITY.md](SECURITY.md) and [Deployment Modes](#deployment-modes-local-vs-shared)).

## Screenshots

### Landing & Overview
![DuckLens Overview](docs/screenshots/home.png)

### SQL Workbench & Live Results
![DuckLens SQL Workbench](docs/screenshots/workbench.png)

### OpenTelemetry Observability & Python Venv Admin
![DuckLens Observability Admin](docs/screenshots/observability.png)

## Key Features

- **Local, ZIP & S3 Data Sources:** Mount local Parquet/CSV files or folders via native OS file/folder picker (macOS, Linux, Windows) with a headless directory browser fallback, drag-and-drop `.zip` archives with auto-extraction, or browse and query `s3://` buckets (AWS, Cloudflare R2, MinIO) with AES-256 encrypted secrets.
- **Databricks Unity Catalog:** Attach remote Unity Catalog Delta tables using DuckDB's `unity_catalog` and `delta` extensions, browse schemas/tables, and join them with local or S3 datasets.
- **SQL Workbench:** CodeMirror 6 editor with syntax highlighting, schema-aware column autocomplete, SQL formatting, Run Selection, instant query cancellation, and **CSV / JSON / Parquet** exports.
- **Visual `SUMMARIZE` Profiling:** One-click column statistics, null-% bars, numeric quartile distribution spark-bars, and configurable scan sampling (`100%`, `25%`, `10%`, `1%`).
- **Stateful Jupyter Notebooks (`.ipynb`):** Mix Markdown, DuckDB SQL, and persistent Python 3 cells (with `last_sql_rows` and `sources` bridged automatically), plus full `.ipynb` v4.5 import & export.
- **Workspaces & Live Dashboards:** Organize datasets, saved queries + result snapshots, visualizations, and notebooks per workspace, and refresh all dashboard charts live in one click.
- **Local Storage Guardrails & Extensible Backends (`local` | `memory`):** Ships as a single local-first binary with per-workspace `.duckdb` files, disk quotas, `Statfs` free-disk floor, spill caps, and Workbench sidebar **Storage Meter + Compact / Reset DB** controls. Also exposes clean Go extension hooks (`duckengine.RegisterStorageBackend`, `services.RegisterStorageEnvParser`, `bootstrap.Options(packages...)`, `bootstrap.RegisterSharedProps`) so distributed/SaaS editions (like `ducklens-cloud`) can plug in DuckLake, multi-tenancy, and billing without forking.
- **Observability & Governance:** Built-in OpenTelemetry tracing, structured `slog` logging, reusable `auth.Ability` policies, and an `/admin/observability` page for slow DuckDB queries, extension failures, Python kernel restarts, and venv package management.

---

## User Journeys & Onboarding

New to DuckLens? Follow the step-by-step guides in [docs/user-journeys/](docs/user-journeys/README.md):
1. [Your First 5 Minutes (Local Files, Grid & Profiling)](docs/user-journeys/01-first-5-minutes-local-files.md)
2. [Power SQL, Parameters & Query Profiler](docs/user-journeys/02-sql-workbench-and-profiler.md)
3. [S3, Lakehouse (Delta/Iceberg), DB Attach & Unity Catalog](docs/user-journeys/03-s3-lakehouse-and-unity-catalog.md)
4. [Python Notebooks & Live Dashboards](docs/user-journeys/04-notebooks-and-dashboards.md)
5. [Operating DuckLens Safely (Security, Storage & Observability)](docs/user-journeys/05-admin-security-and-storage.md)
6. [Instant File Drop, Instant Run & Embedded Terminal](docs/user-journeys/06-instant-file-drop-and-terminal.md)
7. [Data Contracts, Git-Native Workspaces & Headless CLI](docs/user-journeys/07-data-contracts-and-git-cli.md)
8. [Local AI Analyst & Fix with AI](docs/user-journeys/08-local-ai-analyst.md)

---

## Local Install & Run

### Prerequisites

- **Go 1.27+** (with CGO enabled for native DuckDB)
- **Node.js 22+** and `npm`
- **Python 3** (optional, for Python notebook cells)

### 1. Configure `.env` with Interactive `setup` (Recommended)

Build the binary and run the interactive setup wizard—it prompts for storage settings, generates `APP_KEY`, writes `.env`, and runs database migrations:

```bash
go build -o app .

# Local mode (SQLite + per-workspace .duckdb files)
./app setup --mode=local

# In-memory mode (ephemeral sessions)
./app setup --mode=memory --non-interactive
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

### Local Docker Compose Preset

A ready-made local preset (SQLite + persistent `.duckdb` workspace volume with disk quota protection) is included under `deploy/local/`:

```bash
docker compose -f deploy/local/docker-compose.local.yml up --build
```

### Standard Build & Run

```bash
docker build -t ducklens .
docker run -p 127.0.0.1:8002:8002 \
  -v ducklens_storage:/app/storage \
  -e DUCKLENS_ADMIN_EMAILS="admin@company.com" \
  -e DUCKLENS_ALLOW_REGISTRATION=true \
  ducklens
```

The Docker image defaults to hardened shared mode (`DUCKLENS_MODE=shared`, `DUCKLENS_ENABLE_PYTHON=false`, `DUCKLENS_ALLOW_REGISTRATION=false`). For initial admin signup, pass `-e DUCKLENS_ALLOW_REGISTRATION=true` alongside `DUCKLENS_ADMIN_EMAILS`, create your admin account, and then restart without `DUCKLENS_ALLOW_REGISTRATION=true`.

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

### Deployment Modes (`local` vs `shared`)

> **Do not expose DuckLens to untrusted networks.** See [SECURITY.md](SECURITY.md) for the full threat model and hardening checklist.

| Variable | Description | Default |
| --- | --- | --- |
| `DUCKLENS_MODE` | Deployment security mode: `local` (single-user loopback) or `shared` (sandboxed DuckDB, closed registration, Python off, explicit admin allowlist) | `local` |
| `SERVER_HOST` | Bind address (`127.0.0.1` default in `local`; non-loopback binds are refused unless `DUCKLENS_MODE=shared`) | `127.0.0.1` (`local`) / `0.0.0.0` (`shared`) |
| `DUCKLENS_ALLOW_REGISTRATION` | Enable or disable `/register` self-signup. In `shared` mode, temporarily set `DUCKLENS_ALLOW_REGISTRATION=true` with `DUCKLENS_ADMIN_EMAILS` for initial admin signup, then disable it. | `true` (`local`) / `false` (`shared`) |
| `DUCKLENS_ALLOWED_DIRS` | Comma-separated local directories permitted for file sources and sandboxed DuckDB reads (also enables DuckDB sandboxing in `local` mode when set) | _(blank)_ |

### Storage Backend (`DUCKLENS_STORAGE_MODE`)

| Mode | Where Tables Live | Container Disk Protection | Best For |
| --- | --- | --- | --- |
| `local` *(default)* | `ws_<id>.duckdb` on local disk / volume | `DUCKDB_MAX_TEMP_SIZE` + `DUCKDB_MAX_WORKSPACE_MB` quota + `Statfs` free-disk floor + Workbench **Compact** / **Reset DB** | Laptop, single-node VPS, Fly volume |
| `memory` | In-memory only | Spill-only, hard-capped | CI tests, stateless demos |

> Looking for distributed cloud storage (**DuckLake** + PostgreSQL + S3/R2/MinIO), multi-tenant organizations, SSO, or billing? Those live in the companion **`ducklens-cloud`** repo, which imports `github.com/appsyslab/ducklens` as a Go module and registers extensions via `duckengine.RegisterStorageBackend` and `bootstrap.Options(cloud.Package())`.

| Variable | Description | Default |
| --- | --- | --- |
| `DUCKLENS_STORAGE_MODE` | Active storage backend (`local`, `memory`, or any registered custom mode) | `local` |
| `DUCKDB_MEMORY_LIMIT` | DuckDB per-session memory cap (`SET memory_limit`) | `4GB` |
| `DUCKDB_TEMP_DIR` | Spill directory for out-of-core operations (`SET temp_directory`) | `storage/framework/duckdb_tmp` |
| `DUCKDB_MAX_TEMP_SIZE` | Hard cap on spill directory size (`SET max_temp_directory_size`) | `2GB` |
| `DUCKDB_WORKSPACES_DIR` | Directory holding per-workspace `ws_<id>.duckdb` files (`local` mode) | `storage/app/private/workspaces` |
| `DUCKDB_MAX_WORKSPACE_MB` | Per-workspace disk quota in MB (`local` mode; `0` = unlimited) | `1024` |
| `DUCKDB_MIN_FREE_DISK_MB` | Minimum free volume space floor in MB via `Statfs` (`local` mode; `0` = disabled) | `512` |

### Python Venv, Package Allowlist & Nexus / PyPI

Configure in `.env` or container environment variables. Admins can also inspect installed packages and install allowed packages directly from `/admin/observability`.

| Variable | Description | Default |
| --- | --- | --- |
| `DUCKLENS_ENABLE_PYTHON` | Enable or disable Python notebook cells (defaults to `true` only in `local` loopback mode; `false` in `shared` or non-loopback deployments) | `true` (`local` loopback) / `false` (`shared`) |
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
| `DUCKLENS_ADMIN_EMAILS` | Comma-separated admin emails allowed to access `/admin/observability` (blank allows access **only** in `local` loopback mode; denies all users in `shared` or non-loopback mode) | _(blank)_ |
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
