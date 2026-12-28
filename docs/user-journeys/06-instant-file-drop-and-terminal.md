# Journey 6: Instant File Drop, Instant Run & Embedded Terminal

**Goal:** Drag and drop local data files anywhere onto the Workbench for an instant `LIMIT 1000` preview, and run quick SQL or metadata checks inside the embedded DuckDB terminal drawer.

---

## Step 1: Drag & Drop Any Supported File

Drag a file directly onto the **Workbench** window to trigger the **Drop to Register & Preview** overlay.

Supported formats:
- **Columnar & Text:** `.parquet`, `.csv`, `.csv.gz`, `.tsv`, `.json`, `.ndjson`, `.jsonl`, `.json.gz`, `.xlsx`
- **Databases (read-only attach):** `.duckdb`, `.db`, `.sqlite`, `.sqlite3`
- **Archives:** `.zip` (extracted and registered automatically)

### Upload & Registration Limits
| Drop Type | Endpoint | Max Size | Notes |
| :--- | :--- | :--- | :--- |
| Single data file | `POST /sources/upload` | **256 MB** | Stored privately under `storage/app/private/uploads/user_<id>/<uuid>/` |
| `.zip` archive | `POST /sources/upload-zip` | **128 MB** | Extracts supported data files inside the archive |

---

## Step 2: Instant Run Safety & Auto-Summarize

After registering a dropped file, DuckLens automatically protects your browser and DuckDB session:

1. **Instant Preview (`LIMIT 1000`):** Flat-file sources immediately execute:
   ```sql
   SELECT *
   FROM "<alias>"
   LIMIT 1000;
   ```
   The preview limit is capped at `1,000` rows so large files stay responsive on drop.
2. **Safe Alias Normalization:** Filenames are converted to lowercase SQL-safe identifiers (`a-z`, `0-9`, `_`), truncated to 54 characters, prefixed with `t_` if starting with a digit, renamed from `ws` to `ws_db`, and suffixed (`_2`, `_3`, ...) on name collisions.
3. **Read-Only Database Attach:** Dropped `.duckdb`, `.db`, `.sqlite`, and `.sqlite3` files are attached with `{"read_only":true}` instead of running a table preview.
4. **Optional Auto-`SUMMARIZE`:** Toggle **Also run SUMMARIZE after drop** directly on the drop overlay to automatically profile flat-file drops (skipped for attached databases). This preference is remembered in your browser under `ducklens:filedrop:autoSummarize`.

---

## Step 3: Use the Embedded DuckDB Terminal Drawer

Click the **Terminal** button in the bottom-right corner of the Workbench, or press **`Ctrl + \``** (or **`Cmd + \``** on macOS) to toggle the **DuckDB Terminal** drawer. Press **`Escape`** to close it.

### Built-In Meta-Commands
| Command | Description |
| :--- | :--- |
| `.tables` | List persistent workspace tables and views with row and column counts |
| `.schema <table>` | Show column names and types (falls back to `DESCRIBE "<table>"` for sources) |
| `.sources` | List all attached data sources in the current workspace |
| `.help` | Show available meta-commands and shortcuts |
| `.clear` | Clear terminal output |

### Running SQL in the Terminal
- Any input that does not start with `.` executes directly against DuckDB via `POST /queries/execute`.
- Output is rendered as a monospace ASCII table capped at **100 rows** (`max_rows: 100`) with cell values truncated to **40 characters** for readability.
- Use **`Arrow Up`** / **`Arrow Down`** to navigate command history (your in-progress draft is preserved when returning down).
- Statements that modify objects (`CREATE`, `DROP`, `ALTER`, `TRUNCATE`, `INSERT`, `UPDATE`, `DELETE`, `ATTACH`, `DETACH`) automatically refresh the **Workspace Tables** sidebar list.

**Next:** [Journey 7: Data Contracts, Git-Native Workspaces & Headless CLI →](07-data-contracts-and-git-cli.md)
