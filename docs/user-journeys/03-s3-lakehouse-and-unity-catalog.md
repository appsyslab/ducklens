# Journey 3: S3, Lakehouse (Delta/Iceberg), DB Attach & Unity Catalog

**Goal:** Query remote S3/R2/MinIO buckets, mount Delta Lake and Apache Iceberg folders, attach existing `.duckdb`/`.sqlite` databases, and join them with Databricks Unity Catalog.

---

## Step 1: Query S3, Cloudflare R2, or MinIO

1. Click **S3 Profiles** in the Workbench header to save a credential profile:
   - **Auth modes:** AWS credential chain/profile, explicit Access Key + Secret (+ optional Session Token), or Anonymous access.
   - **Custom endpoints:** Point to Cloudflare R2, MinIO, or GCS S3-interop with `vhost` or `path` URL style.
   - All secrets are encrypted at rest with `APP_KEY` (AES-256).
2. Open **+ Add Source → S3**, enter a prefix like `s3://my-bucket/events/2026/`, and click **List files** to browse objects visually and pick a file or glob (`*.parquet`).

---

## Step 2: Mount Delta Lake & Apache Iceberg Tables

DuckLens detects Delta Lake (`_delta_log/`) and Apache Iceberg (`metadata/*.metadata.json`) automatically:
- **Local folders:** Click **+ Add Source → Select folder**, pick the table root directory, leave **Format** on `Auto-detect`, and register.
- **S3 / R2 / MinIO:** Point an S3 source at the table prefix and select `Delta Lake` or `Apache Iceberg` (or `Auto-detect`).
- **`.zip` archives:** Drop a zipped Delta or Iceberg table in the **ZIP Upload** tab.

---

## Step 3: Attach Existing `.duckdb` or `.sqlite` Databases

You can mount existing local DuckDB (`.duckdb`, `.db`) or SQLite (`.sqlite`, `.sqlite3`) files without importing or copying data:
1. Open **+ Add Source → Local**, select your `.duckdb` or `.sqlite` file, and give it an alias (for example `legacy_app` — note that `ws` is reserved for the active workspace).
2. Choose **Read-Only** *(default and recommended)* or **Read-Write** *(available on loopback connections or when `DUCKLENS_ALLOW_DB_WRITE=true`)*.
3. Expand the attached database directly in the sidebar to browse its tables/views and run **Sample**, **Summarize**, or **Insert `SELECT`** (`SELECT * FROM legacy_app.main.users LIMIT 1000`).

---

## Step 4: Connect Databricks Unity Catalog & Join Across Sources

1. Click **Unity Catalog** in the Workbench header and add a connection (Catalog name, Databricks workspace URL, and Personal Access Token—encrypted at rest).
2. Browse Unity Catalog schemas and tables in the sidebar, sample rows, or run `SUMMARIZE`.
3. Join a Unity Catalog Delta table directly with a local Parquet file or S3 drop in one SQL query:
   ```sql
   SELECT
     u.customer_id,
     u.tier,
     COUNT(*) AS local_events
   FROM local_events e
   JOIN uc_prod.core.customers u
     ON e.customer_id = u.customer_id
   GROUP BY 1, 2
   ORDER BY local_events DESC;
   ```

**Next:** [Journey 4: Python Notebooks & Live Dashboards →](04-notebooks-and-dashboards.md)
