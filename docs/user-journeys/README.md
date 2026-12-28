# DuckLens Onboarding & User Journeys

Welcome to **DuckLens**—a local-first visual workbench for **DuckDB** built to explore local files, lakehouse tables, S3-compatible object storage, and Databricks Unity Catalog without spinning up a data warehouse.

Pick the journey that matches what you want to do first:

| Journey | Best For | Time | Guide |
| :--- | :--- | :--- | :--- |
| **1. First 5 Minutes: Local Files & Profiling** | New users getting started with local Parquet, CSV, JSON, Excel, or `.zip` data | ~5 min | [01-first-5-minutes-local-files.md](01-first-5-minutes-local-files.md) |
| **2. Power SQL, Parameters & Query Profiler** | Analytics & data engineers writing reusable SQL, `CREATE TABLE` models, and tuning slow queries | ~10 min | [02-sql-workbench-and-profiler.md](02-sql-workbench-and-profiler.md) |
| **3. S3, Lakehouse (Delta/Iceberg), DB Attach & Unity Catalog** | Joining local files with S3/R2/MinIO, Delta/Iceberg folders, `.duckdb`/`.sqlite`, or Databricks UC | ~10 min | [03-s3-lakehouse-and-unity-catalog.md](03-s3-lakehouse-and-unity-catalog.md) |
| **4. Python Notebooks & Live Dashboards** | Data scientists bridging SQL results into Python 3 (`.ipynb`) and building interactive dashboards | ~10 min | [04-notebooks-and-dashboards.md](04-notebooks-and-dashboards.md) |
| **5. Security, Storage Guardrails & Observability** | Self-hosters and admins configuring shared mode, disk quotas, OTel telemetry, and Python governance | ~10 min | [05-admin-security-and-storage.md](05-admin-security-and-storage.md) |
| **6. Instant File Drop & Embedded Terminal** | Dragging local files for instant `LIMIT 1000` preview and running quick SQL / meta-commands in the terminal drawer | ~5 min | [06-instant-file-drop-and-terminal.md](06-instant-file-drop-and-terminal.md) |
| **7. Data Contracts, Git-Native Workspaces & CLI** | Defining ODCS v3 YAML contracts, drift checks, plain-file workspaces, and headless CI checks | ~10 min | [07-data-contracts-and-git-cli.md](07-data-contracts-and-git-cli.md) |
| **8. Local AI Analyst & Fix with AI** | Using opt-in Ollama / llama.cpp / BYOK endpoints with zero-row-egress defaults, tool calls, and Fix with AI | ~5 min | [08-local-ai-analyst.md](08-local-ai-analyst.md) |

---

## Mental Model: How DuckLens Organizes Your Data

Before diving in, here is how the three catalog sections in the Workbench sidebar differ:

1. **Data Sources** *(ephemeral `TEMP VIEW`s)*: Local files/folders, `.zip` uploads, S3 paths, and attached `.duckdb`/`.sqlite` databases. Mounted automatically on every query without bloating your workspace database.
2. **Workspace Tables** *(persistent `ws_<id>.duckdb`)*: Tables and views you create yourself using `CREATE TABLE` or `CREATE VIEW`. Persisted in your workspace's DuckDB file across restarts.
3. **Unity Catalog** *(remote external catalog)*: Attached Databricks Unity Catalog connections browsed on demand and joinable with your local and S3 sources in the same SQL query.

## Related Docs
- [Product Specification](../product/PRODUCT_SPEC.md)
- [Product Roadmap](../product/ROADMAP.md)
- [Security Guide](../../SECURITY.md)
