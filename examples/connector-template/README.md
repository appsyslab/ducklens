# DuckLens Connector Template

This package is a minimal, zero-extra-dependency example showing how to build a custom DuckLens storage/catalog connector against the [v1 Go Module API Contract](../../docs/architecture/v1-module-contract.md).

## What It Demonstrates

- Implementing `duckengine.StorageBackend` (`Mode`, `Validate`, `PrepareSession`, `Attach`, `Stats`, `Compact`, `Reset`, `DeleteWorkspace`).
- Implementing the optional `duckengine.SandboxPolicyProvider` interface for `DUCKLENS_MODE=shared` sandboxing.
- Registering a custom mode via `duckengine.RegisterStorageBackend("template", New)`.
- Registering startup env-var parsing via `services.RegisterStorageEnvParser("template", ...)`.
- Per-workspace mutex locking and clean error handling without logging credentials.

## Run Tests

From the `oss/` module root:

```bash
go test -race -count=1 ./examples/connector-template/...
```

## Adapting for Real Backends

1. Rename `ModeName` and the package to match your connector (e.g., `postgres`, `mysql`, `bigquery`, `motherduck`).
2. Read DSNs or tokens from environment variables inside `RegisterEnvParser()` and store parsed values in `StorageConfig.Extra`.
3. Replace the `ATTACH` SQL in `Attach(ctx, conn, e, workspaceID)` with your target DuckDB extension and connection string.
4. Set `NeedsExternalAccess: true` in `SandboxPolicy()` if the backend connects over the network.
5. Import your connector package in your custom `main.go` and call `Register()` and `RegisterEnvParser()` before `laravel.New(bootstrap.Options(...))`.

See [Building Community Connectors](../../docs/guides/community-connectors.md) for PostgreSQL, MySQL, BigQuery, and MotherDuck SQL patterns.
