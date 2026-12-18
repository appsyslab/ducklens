# Journey 2: Power SQL, Parameters & Query Profiler

**Goal:** Organize multi-tab SQL workflows, write reusable `{{param}}` queries, persist materialized tables in your workspace database, and diagnose slow queries with `EXPLAIN ANALYZE`.

---

## Step 1: Work Across Multi-Tab SQL Scratchpads

Above the SQL editor, the **Tab Bar** lets you keep multiple queries open per workspace:
- Click **`+`** to open a new SQL tab.
- Double-click a tab title to rename it (e.g., `Revenue Check`, `Staging Build`).
- Every edit autosaves per workspace in your browser—switching workspaces preserves each workspace's tabs independently.
- Highlight a subset of SQL and click **Run Selection** to execute only the highlighted statement.
- Long-running query? Click **Cancel** at any time to abort execution immediately.

---

## Step 2: Parameterized Queries (`{{param}}`) & SQL Snippets

Turn ad-hoc SQL into reusable templates using `{{param}}` placeholders:

```sql
SELECT
  region,
  COUNT(*) AS orders,
  SUM(amount) AS revenue
FROM sales
WHERE order_date >= {{start_date|date:2026-01-01}}
  AND region = {{region|string:us-east}}
  AND amount >= {{min_amount|number:100}}
GROUP BY region
ORDER BY revenue DESC;
```

Supported parameter types:
- `{{name}}` or `{{name:default}}` *(defaults to `string`)*
- `{{name|string:default}}` — safely escaped SQL string literal
- `{{name|number:default}}` — validated numeric literal
- `{{name|boolean:true}}` — `true` / `false`
- `{{name|date:2026-01-01}}` — validated ISO date/timestamp literal
- `{{name|identifier:col_name}}` — validated & double-quoted SQL identifier

As soon as a `{{...}}` token appears in your SQL, an inline **Parameters Bar** appears below the editor so you can fill values, preview the substituted SQL, and run, profile, summarize, export, or save the query/chart with its parameter defaults.

**Tip:** Open the **Snippets** menu in the editor toolbar to insert built-in DuckDB templates or any of your workspace's **Saved Queries**.

---

## Step 3: Materialize Results Into Workspace Tables

Data Sources are ephemeral `TEMP VIEW`s. When you want to persist transformed tables or views inside your workspace (`ws_<id>.duckdb`), run DDL directly:

```sql
CREATE OR REPLACE TABLE daily_revenue AS
SELECT
  DATE_TRUNC('day', order_date) AS day,
  region,
  SUM(amount) AS revenue
FROM sales
GROUP BY 1, 2;
```

The **Workspace Tables** sidebar section refreshes automatically after `CREATE`/`DROP`/`ALTER` statements, showing:
- Table or view badge and estimated row count
- Expandable column names & DuckDB types
- One-click **Sample**, **Summarize**, **Insert `SELECT`**, and **Drop** actions

Persistent workspace tables also appear in SQL editor autocomplete.

---

## Step 4: Tune Slow Queries With the Visual `EXPLAIN ANALYZE` Profiler

1. Toggle **Run & Profile** in the SQL toolbar and execute your query.
2. Switch to the **Profile** output tab to inspect:
   - **Interactive Operator DAG:** Physical DuckDB operators (`PARQUET_SCAN`, `HASH_JOIN`, `HASH_GROUP_BY`, etc.) color-coded by share of wall time and output cardinality.
   - **Node Inspector:** Click any operator node to view self time, wall time, % of total, cardinality, and DuckDB `extra_info` (filters pushed down, join keys, etc.).
   - **Bottleneck Table:** Sortable breakdown of the slowest operators so you know immediately whether to add filters, adjust join order, or materialize an intermediate table.

**Next:** [Journey 3: S3, Lakehouse (Delta/Iceberg), DB Attach & Unity Catalog →](03-s3-lakehouse-and-unity-catalog.md)
