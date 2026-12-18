# Security Policy

> **Warning:** Do not expose DuckLens to untrusted networks.

## Reporting a Vulnerability

If you discover a security vulnerability in DuckLens, please report it responsibly rather than opening a public GitHub issue:

1. Use GitHub's private **Security Advisories** ("Report a vulnerability") on the repository, or contact the maintainers privately.
2. Include a clear description of the issue, reproduction steps, affected versions/configuration (`DUCKLENS_MODE=local` vs `shared`), and any suggested mitigation.
3. Allow reasonable time for triage and a coordinated fix before public disclosure.

## Deployment Security Model (`local` vs `shared`)

DuckLens supports two explicit deployment modes controlled by `DUCKLENS_MODE`:

| Capability / Default | `DUCKLENS_MODE=local` *(default)* | `DUCKLENS_MODE=shared` |
| --- | --- | --- |
| Default `SERVER_HOST` | `127.0.0.1` (loopback only; non-loopback bind refused at startup) | `0.0.0.0` (or explicit bind address) |
| DuckDB SQL Sandbox | Off unless `DUCKLENS_ALLOWED_DIRS` is set | **Enabled** (`allowed_directories` / `enable_external_access=false` / `lock_configuration=true` + SQL statement validator) |
| Self-Registration (`DUCKLENS_ALLOW_REGISTRATION`) | `true` | **`false`** (returns `403 Forbidden`) |
| Python Notebook Kernel (`DUCKLENS_ENABLE_PYTHON`) | `true` (loopback only) | **`false`** (blocks `/notebooks/run-cell` Python and `/admin/python/install`) |
| Admin Access (`DUCKLENS_ADMIN_EMAILS` empty) | Allowed on loopback only | **Denied for all users** until `DUCKLENS_ADMIN_EMAILS` is explicitly configured |

### Local Mode (`DUCKLENS_MODE=local`)
- Intended strictly for **single-user local development** on `127.0.0.1`, `localhost`, or `::1`.
- DuckLens refuses to start the HTTP server in `local` mode if `SERVER_HOST` is set to a non-loopback address (such as `0.0.0.0`).
- Local filesystem access and Python notebook execution are available for the local operator.

### Shared / Container Mode (`DUCKLENS_MODE=shared`)
- Required whenever binding to a non-loopback interface (Docker containers, private team servers, VMs).
- **DuckDB Session Sandboxing:** After trusted engine setup (workspace database attach, configured extensions, secrets, and views), DuckLens disables extension auto-install/auto-load/community extensions, restricts local filesystem access via `allowed_directories` (or disables `LocalFileSystem`), locks configuration (`SET lock_configuration = true`), and validates user SQL to reject `INSTALL`, `LOAD`, `ATTACH`, `DETACH`, `PRAGMA`, `SET`, `RESET`, `EXPORT`, `CALL`, `CREATE/DROP SECRET`, `COPY ... TO/FROM`, and sensitive inspection/file/env functions (`getenv`, `current_setting`, `duckdb_secrets`, `duckdb_settings`, `duckdb_databases`, `read_text`, `read_blob`).
- **Closed Registration by Default:** `/register` returns `403 Forbidden` unless `DUCKLENS_ALLOW_REGISTRATION=true` is explicitly set. To bootstrap an initial administrator account in a fresh shared deployment, temporarily set `DUCKLENS_ALLOW_REGISTRATION=true` and `DUCKLENS_ADMIN_EMAILS="admin@example.com"`, register the admin account, and then remove `DUCKLENS_ALLOW_REGISTRATION=true`.
- **Python Disabled by Default:** Python notebook cells execute arbitrary Python code in a host/container subprocess and are **not** sandboxed. Keep `DUCKLENS_ENABLE_PYTHON=false` in shared deployments unless every user is fully trusted and the process runs inside an isolated container/VM.
- **Explicit Admin Allowlist:** When `DUCKLENS_ADMIN_EMAILS` is empty in `shared` mode, no user has access to `/admin/observability` or `/admin/python/install`.

## Hardening Checklist for Shared Deployments

1. Place DuckLens behind a TLS-terminating reverse proxy with network access controls (VPN, Zero Trust, or private VPC), and set `SESSION_SECURE_COOKIE=true` (and `APP_URL=https://...`).
2. Set a unique, persistent `APP_KEY` (`./app key:generate`).
3. Set `DUCKLENS_MODE=shared`, `DUCKLENS_ALLOW_REGISTRATION=false`, and `DUCKLENS_ENABLE_PYTHON=false`.
4. Set `DUCKLENS_ADMIN_EMAILS` to explicit administrator email addresses.
5. If local datasets are needed, restrict them to a dedicated directory via `DUCKLENS_ALLOWED_DIRS` and run the process as a non-root OS user.
