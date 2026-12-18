# Journey 5: Operating DuckLens Safely (Security, Storage & Observability)

**Goal:** Understand local vs. shared deployment modes, manage workspace DuckDB disk usage, and monitor query performance and Python packages in `/admin/observability`.

---

## Step 1: Choose the Right Deployment Mode

- **Single-User Laptop (`DUCKLENS_MODE=local`, default):**
  - Binds strictly to `127.0.0.1`.
  - Auto-logs into the local default user.
  - Python cells enabled by default (`DUCKLENS_ENABLE_PYTHON=true`).
- **Docker / Shared Team Server (`DUCKLENS_MODE=shared`):**
  - Enforces user authentication, session cookies, and CSRF protection.
  - Registration is disabled by default (`DUCKLENS_ALLOW_REGISTRATION=false`).
  - Python execution is disabled by default (`DUCKLENS_ENABLE_PYTHON=false`).
  - DuckDB runs in sandboxed SQL mode (`ValidateUserSQL`) and blocks SSRF targets on S3/UC endpoints.
- **Filesystem Allowlist:** Set `DUCKLENS_ALLOWED_DIRS=/data,/exports` to restrict local file picking, directory browsing, and `.duckdb`/`.sqlite` attach to approved directories.

See [SECURITY.md](../../SECURITY.md) for the full hardening checklist.

---

## Step 2: Monitor & Reclaim Workspace Storage

In `local` storage mode, each workspace stores persistent tables in its own `ws_<id>.duckdb` file, protected by:
- `DUCKDB_MAX_TEMP_SIZE` (spill cap)
- `DUCKDB_MAX_WORKSPACE_MB` (per-workspace quota)
- `DUCKDB_MIN_FREE_DISK_MB` (volume free-space floor)

In the Workbench sidebar **Storage Meter**, you can:
- Watch live workspace `.duckdb` size vs. quota and free volume space.
- Click **Compact** (`FORCE CHECKPOINT` / `VACUUM`) to reclaim space after dropping or overwriting tables.
- Click **Reset DB** to wipe persistent workspace tables and start fresh.

*(For stateless CI or ephemeral demos, configure `./app setup --mode=memory`.)*

---

## Step 3: Monitor Queries, Source Warnings & Python Packages

Navigate to **`/admin/observability`** (available to users listed in `DUCKLENS_ADMIN_EMAILS`):
- **OpenTelemetry & Slow Queries:** Inspect `duckdb.query`, `duckdb.summarize`, and `duckdb.extension.load` spans and slow queries exceeding `DUCKLENS_SLOW_QUERY_MS`.
- **Source Warnings:** If a registered source fails to mount (for example, a moved local file or expired S3 credentials), DuckLens surfaces the warning in the Workbench sidebar and logs a `source_warning` event here instead of failing silently.
- **Python Environment Governance:** Inspect installed packages in the active `.venv` and install approved packages governed by `DUCKLENS_PYTHON_ALLOWED_PACKAGES` and `DUCKLENS_PIP_INDEX_URL` (for example, an internal Nexus or Artifactory PyPI mirror).
