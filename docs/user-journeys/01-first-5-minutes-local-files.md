# Journey 1: Your First 5 Minutes (Local Files, Grid & Profiling)

**Goal:** Start DuckLens, load your first dataset, explore 100k+ rows in the virtualized grid, inspect nested `STRUCT`/`LIST`/`MAP` columns, and run visual `SUMMARIZE` profiling.

---

## Step 1: Start DuckLens Locally

If you haven't started the server yet:

```bash
go build -o app .
./app setup --mode=local
npm install && npm run types:check && npm run build
./app serve
```

Open **http://localhost:8002** in your browser. In `local` mode, DuckLens binds strictly to `127.0.0.1` and gives you a ready-to-use default workspace.

---

## Step 2: Load Your First Dataset

In the left sidebar under **Data Sources**, click **+ Add Source** (or click **Demo CSV** inside the modal for an instant sample dataset).

### Option A — Local File or Folder (macOS, Linux, Windows)
1. Click **Select file** to pick a single `.parquet`, `.csv`, `.tsv`, `.csv.gz`, `.json`/`.ndjson`, or `.xlsx` file—or click **Select folder** to mount a directory of partitioned files.
   - *Headless / Docker / SSH?* If no desktop GUI is available, DuckLens automatically opens the built-in folder browser so you can navigate allowed directories right in the web UI.
2. When selecting a folder, use the **File type** toggle (`auto`, `parquet`, `csv`, `tsv`) to generate a recursive glob like `/data/sales/**/*.parquet`, or keep `auto` for Delta Lake / Apache Iceberg directories.
3. Choose an alias (e.g., `sales`)—this becomes the SQL table name you query.

### Option B — Drag-and-Drop `.zip` Archive
Switch to the **ZIP Upload** tab in the modal and drop a `.zip` containing CSV or Parquet files (up to 128 MiB). DuckLens extracts and registers each data file automatically.

---

## Step 3: Run Your First Query & Explore the 100k Grid

1. In the SQL editor, type or click **Sample** on `sales` in the sidebar:
   ```sql
   SELECT *
   FROM sales
   LIMIT 1000;
   ```
2. Press **`Cmd + Enter`** (macOS) or **`Ctrl + Enter`** (Linux/Windows) to execute.
3. **Need more rows?** Use the row-limit selector next to **Run** (`1,000`, `10,000`, `50,000`, `100,000`). The 2D virtualized grid scrolls at 60 FPS across both rows and columns.
4. **Filter & Sort:** Use the quick filter bar above the grid or click any column header to sort.
5. **Inspect Nested Cells:** If your Parquet or JSON dataset has `STRUCT`, `LIST`, `MAP`, or `JSON` columns, click the compact `{…}` / `[…}` pill in any cell to open the right-hand **Cell Inspector** drawer with a collapsible tree view, raw JSON tab, and one-click path/value copy.
6. **Copy or Export:**
   - **Copy Markdown** / **Copy SQL `IN (...)`** from the grid toolbar or column header (capped at 10,000 rows to keep the browser responsive).
   - **Export** full query results directly to **CSV**, **JSON**, or **Parquet** via the toolbar.

---

## Step 4: One-Click `SUMMARIZE` Profiling

1. Click **Summarize** on any source in the sidebar (or switch to the **Summarize** output tab after running a SQL query).
2. Choose a scan sample rate (`100%`, `25%`, `10%`, `1%`) for large datasets.
3. Review:
   - **Data-Quality Callouts** at the top and on individual columns (100% null, high null %, constant value, unique/ID-like key, high skew).
   - **Inline SVG Mini-Histograms** for numeric columns.
   - **Top-K Frequency Bars** for categorical/text columns.

**Next:** [Journey 2: Power SQL, Parameters & Query Profiler →](02-sql-workbench-and-profiler.md)
