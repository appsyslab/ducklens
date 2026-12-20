# Building Community Storage & Catalog Connectors

DuckLens exposes a stable v1 Go module contract (`github.com/appsyslab/ducklens`) so you can register custom storage and catalog backends without modifying core DuckLens code.

See the [v1 Go Module API Contract](../architecture/v1-module-contract.md) for full stability guarantees and method signatures, and [`examples/connector-template/`](../../examples/connector-template/README.md) for a minimal, compiling starter adapter.

---

## 1. How Connectors Plug In

A connector is a Go package that:

1. Implements `duckengine.StorageBackend` (and optionally `duckengine.SandboxPolicyProvider`).
2. Registers a factory via `duckengine.RegisterStorageBackend(mode, factory)`.
3. *(Optional)* Registers an environment parser via `services.RegisterStorageEnvParser(mode, parser)` to validate env vars at startup and populate `cfg.Extra`.
4. Is imported by your custom `main.go` before calling `laravel.New(bootstrap.Options(...))`.

```go
package main

import (
    "log"
    "os"

    laravel "go.laravel.com"

    "github.com/appsyslab/ducklens/bootstrap"
    "github.com/appsyslab/ducklens/examples/connector-template"
    "github.com/appsyslab/ducklens/services"
)

func main() {
    services.ApplyLocalBindDefault()
    connector.Register()
    connector.RegisterEnvParser()

    app, err := laravel.New(bootstrap.Options())
    if err != nil {
        log.Fatal(err)
    }
    defer app.Close()

    if err := app.Run(os.Args[1:]); err != nil {
        log.Fatal(err)
    }
}
```

Select your connector at runtime with:

```bash
DUCKLENS_STORAGE_MODE=myconnector ./ducklens serve
```

---

## 2. Implementing `duckengine.StorageBackend`

Every backend implements 8 methods:

| Method | Responsibility |
| :--- | :--- |
| `Mode() string` | Return your canonical lowercase mode name (e.g., `"postgres"`). |
| `Validate() error` | Validate configuration at boot time; fail fast before accepting queries. |
| `PrepareSession(workspaceID int64) (func(), error)` | Enforce quotas and acquire per-workspace locks if needed. Always return a non-nil `release` callback when `err == nil`. |
| `Attach(ctx, conn, e, workspaceID) error` | Run DuckDB SQL (`INSTALL`, `LOAD`, `ATTACH`, `USE`) on `conn` to mount the workspace catalog. |
| `Stats(workspaceID int64) (StorageStats, error)` | Report usage, limits, `Location`, and whether `Compact`/`Reset` are supported. |
| `Compact(ctx, e, workspaceID) (StorageStats, error)` | Reclaim unused space (`CHECKPOINT` / `VACUUM`) or return an explicit unsupported error. |
| `Reset(ctx, workspaceID) (StorageStats, error)` | Clear persistent workspace state or return an explicit unsupported error. |
| `DeleteWorkspace(workspaceID int64) error` | Clean up remote/local resources when a workspace is deleted. |

### Declaring Sandbox Requirements (`SandboxPolicyProvider`)

When DuckLens runs in shared mode (`DUCKLENS_MODE=shared`) or with `DUCKLENS_ALLOWED_DIRS`, DuckDB session sandboxing restricts local filesystem and external access. Implement `duckengine.SandboxPolicyProvider` to declare what your connector needs:

```go
func (b *MyBackend) SandboxPolicy() duckengine.StorageSandboxPolicy {
    return duckengine.StorageSandboxPolicy{
        AllowedDirs:         []string{b.localCacheDir}, // optional local dirs
        NeedsExternalAccess: true,                      // true for remote DBs/clouds
    }
}
```

---

## 3. Common Connector Patterns

Use DuckDB's official and community extensions inside `Attach(ctx, conn, e, workspaceID)` with credentials read from environment variables or a secret manager (never hard-code secrets in SQL templates or logs).

### PostgreSQL (`postgres` extension)

- **Sandbox policy:** `NeedsExternalAccess: true`
- **Env vars:** `PG_DSN` (or host/port/db/user/password assembled into a libpq connection string)
- **Attach pattern:**
  ```sql
  INSTALL postgres;
  LOAD postgres;
  ATTACH '<dsn>' AS ws (TYPE POSTGRES, SCHEMA 'public');
  USE ws;
  ```
- **Maintenance:** Set `CanCompact: false` / `CanReset: false` unless your connector explicitly manages per-workspace schemas or databases.

### MySQL (`mysql` extension)

- **Sandbox policy:** `NeedsExternalAccess: true`
- **Env vars:** `MYSQL_DSN` (e.g., `host=127.0.0.1 user=readonly database=analytics`)
- **Attach pattern:**
  ```sql
  INSTALL mysql;
  LOAD mysql;
  ATTACH '<dsn>' AS ws (TYPE MYSQL);
  USE ws;
  ```
- **Tip:** Prefer read-only credentials in shared deployments, or pass `READ_ONLY` in the `ATTACH` options when writes should be disabled.

### BigQuery (`bigquery` community extension)

- **Sandbox policy:** `NeedsExternalAccess: true`
- **Env vars:** `GCP_PROJECT`, `GOOGLE_APPLICATION_CREDENTIALS` (add its parent directory to `AllowedDirs` only if required locally, and never expose credentials in `StorageStats.Location`).
- **Attach pattern:**
  ```sql
  INSTALL bigquery FROM community;
  LOAD bigquery;
  ATTACH 'project=<project>' AS ws (TYPE bigquery, READ_ONLY);
  USE ws;
  ```

### MotherDuck (`md:` catalog)

- **Sandbox policy:** `NeedsExternalAccess: true`
- **Env vars:** `MOTHERDUCK_TOKEN` (scoped per environment or user)
- **Attach pattern:**
  ```go
  // Attach a workspace-scoped database in MotherDuck
  // e.g. md:<database_name> with motherduck_token set via DuckDB secret or env.
  ```
  ```sql
  CREATE OR REPLACE SECRET md_secret (
      TYPE motherduck,
      TOKEN '<token>'
  );
  ATTACH 'md:<workspace_db>' AS ws;
  USE ws;
  ```

---

## 4. Security Checklist

- **No hardcoded credentials:** Read tokens/DSNs from environment variables inside `services.RegisterStorageEnvParser`, storing only parsed config in `StorageConfig.Extra`.
- **No secrets in errors or stats:** Never include DSNs with passwords or bearer tokens in `StorageStats.Location`, error messages, or log lines.
- **SQL quoting:** Always single-quote string literals safely (escape `'` as `''`) and validate catalog/schema identifiers before interpolating into `ATTACH` or `USE`.
- **Per-workspace isolation:** Scope catalogs or schemas by `workspaceID` so one workspace cannot read or overwrite another workspace's data.
- **Concurrency safety:** Use per-workspace locks in `PrepareSession` (or handle concurrent access safely in the remote engine) and always honor `ctx` cancellation.
