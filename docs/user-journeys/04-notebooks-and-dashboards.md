# Journey 4: Python Notebooks & Interactive Dashboards

**Goal:** Bridge SQL query results into persistent Python 3 notebooks (`.ipynb`) and turn queries into interactive, exportable dashboards.

---

## Step 1: Stateful Jupyter Notebooks (`.ipynb`)

1. In the sidebar under **Notebooks**, create a new notebook (or click **Import `.ipynb`** to load an existing Jupyter v4.5 notebook).
2. Mix **Markdown**, **DuckDB SQL**, and **Python 3** cells:
   - **SQL cells** run against all registered workspace sources, Workspace Tables, and Unity Catalog connections, rendering results inside a bounded 2D virtualized grid.
   - **Python cells** run in a persistent per-notebook Python 3 kernel with two automatic bridges:
     - `last_sql_rows`: the result rows from the most recent SQL cell.
     - `sources`: metadata for your registered workspace sources.
   ```python
   import pandas as pd

   df = pd.DataFrame(last_sql_rows)
   df.describe()
   ```
3. Need a clean Python state? Click **Restart Kernel** in the notebook toolbar.
4. Click **Export `.ipynb`** at any time to download a standard Jupyter Notebook v4.5 file.

---

## Step 2: Build Visualizations & Export Charts

1. Run a query in the SQL Workbench and click **Visualize** (or create a visualization from a Saved Query).
2. Pick from 7 chart types:
   - **Bar**, **Stacked Bar**, **Line**, **Multi-Series Line**, **Area**, **Scatter**, and **KPI Stat Card**
3. Configure X/Y/series/grouping columns, save it to your workspace, and export any chart directly as **SVG** or **PNG**.

---

## Step 3: Interactive Dashboards, Layout & Cross-Filtering

1. Open the **Dashboard** view in your workspace to see all saved visualizations in a responsive grid.
2. **Customize Layout:** Drag and drop cards to reorder them or toggle column spans—changes persist automatically.
3. **Cross-Filter:** Click a bar/point/category in a card to apply an ephemeral cross-filter chip across sibling cards on the dashboard.
4. **Parameterized Live Refresh:** If your saved charts use `{{param}}` variables (for example `{{region|string:us-east}}`), set the dashboard-level parameter controls and click **Refresh Dashboard** to re-execute every chart live against DuckDB.

**Next:** [Journey 5: Security, Storage Guardrails & Observability →](05-admin-security-and-storage.md)
