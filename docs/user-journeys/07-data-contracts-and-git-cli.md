# Journey 7: Data Contracts, Git-Native Workspaces & Headless CLI

**Goal:** Turn a column profile into an ODCS v3 YAML data contract with drift detection, version your workspace as plain files in Git, and run `open`, `run`, `check`, and `diff` headlessly in CI.

---

## Step 1: Create & Run ODCS v3 Data Contracts

Open the **Contracts** tab in the Results pane—or generate a starter contract directly from a **Summarize Profile** (`POST /workspaces/{workspace}/contracts/generate`).

DuckLens uses an ODCS v3-compatible YAML schema (`apiVersion: v3.0.1`, `kind: DataContract`):

```yaml
apiVersion: v3.0.1
kind: DataContract
id: orders-daily
name: orders-daily
version: 1.0.0
dataset:
  target:
    kind: source          # source | workspace_table | uc | sql
    name: orders
rowCount:
  min: 100
schema:
  - name: order_id
    logicalType: BIGINT
    required: true
    unique: true
  - name: status
    logicalType: VARCHAR
    nullPctMax: 0
    allowedValues: [pending, paid, shipped]
  - name: amount
    logicalType: DOUBLE
    min: "0"
quality:
  - name: no-negative-amounts
    severity: error       # error | warn
    sql: |
      SELECT * FROM {{target}} WHERE amount < 0
```

### Checking for Drift in the UI
- Click **Save** (`POST /workspaces/{workspace}/contracts` / `PUT /contracts/{contract}`) to persist the YAML spec.
- Click **Run Checks** (`POST /contracts/{contract}/run`) to evaluate row-count bounds, column nullability/uniqueness/ranges/enums, custom `quality` SQL rules (must return **0 rows** to pass), and schema drift:
  - **Missing column (`removed`)** → `error`
  - **Type change (`type_changed`)** → `error`
  - **Unexpected new column (`added`)** → `warn`
- Review historical outcomes under **Recent Runs** (`GET /contracts/{contract}/runs`).

---

## Step 2: Organize a Git-Native Workspace Folder

A Git-native DuckLens workspace is a plain directory containing human-readable files:

```text
my-analytics-repo/
├── ducklens.yaml          # Required manifest (version: 1, name, description, defaults)
├── sources.yaml           # Optional dataset list (secret-by-name references only)
├── queries/
│   └── revenue.sql        # Optional YAML --- front-matter for name, description, params
├── notebooks/
│   └── explore.ipynb      # Jupyter v4 notebooks
├── charts/
│   └── revenue.yaml       # Chart definitions (sql_file or sql, chart_type, x/y columns)
├── contracts/
│   └── orders.yaml        # ODCS v3 data contracts (.yaml / .yml)
└── diffs/
    └── orders_check.yaml  # Saved cross-source diff specs (.yaml / .yml)
```

> **No inline secrets:** `ValidateSourcesYAML` rejects `sources.yaml` if it contains inline credential keys (`secret`, `access_key`, `access_key_id`, `secret_access_key`, `session_token`, `password`, `token`, `api_key`). Reference configured profile names via `s3_profile` or `uc_connection` instead.

### Minimal `ducklens.yaml` and `sources.yaml`
```yaml
# ducklens.yaml
version: 1
name: orders-analytics
description: Daily orders checks and revenue queries
defaults:
  sample_pct: 100
  timeout: 60s
```

```yaml
# sources.yaml
sources:
  - name: orders
    path: data/orders.parquet
    format: parquet
```

---

## Step 3: Run the Headless CLI (`open`, `run`, `check`, `diff`)

All four commands run directly from the `ducklens` binary without starting an HTTP server:

```bash
# Validate a Git-native workspace directory and print its summary
ducklens open . --port 8002 --read-only --json

# Execute a SQL file with optional front-matter parameters and file export (.parquet, .csv, .json)
ducklens run ./queries/revenue.sql \
  --workspace . \
  --param start_date=2026-01-01 \
  --format table \
  --limit 1000 \
  --output ./out/revenue.parquet

# Run one contract file or every .yaml/.yml file in a directory (--strict fails on warnings)
ducklens check ./contracts --workspace . --strict --json

# Run a data diff from YAML or explicit flags (--fail-on-diff exits 1 on differences)
ducklens diff ./diffs/orders_check.yaml --workspace . --fail-on-diff --json
ducklens diff --left source:orders_old --right source:orders_new --keys order_id --sample-pct 100 --fail-on-diff --json
```

### Exit Codes
| Code | Meaning |
| :--- | :--- |
| `0` | Success — all checks passed (or no diff / `--fail-on-diff` unset) |
| `1` | Check failure, warning failure under `--strict`, or diff detected under `--fail-on-diff` |
| `2` | Usage, YAML parsing, SQL, config, or runtime error |

---

## Step 4: Automate Checks in GitHub Actions

A ready-to-copy workflow is provided at [`examples/github-actions/ducklens-check.yml`](../../examples/github-actions/ducklens-check.yml). It builds the `ducklens` CLI, runs `ducklens open . --json`, validates all contracts under `./contracts` with `--strict --json`, and executes any `./diffs/*.yaml` specs with `--fail-on-diff --json`:

```yaml
- name: Validate workspace layout
  run: ducklens open . --json

- name: Run ODCS v3 data contracts
  run: ducklens check ./contracts --workspace . --strict --json

- name: Run data diff check
  run: |
    for f in ./diffs/*.yaml; do
      [ -e "$f" ] || continue
      ducklens diff "$f" --workspace . --fail-on-diff --json
    done
```

**Next:** [Journey 8: Local AI Analyst & Fix with AI →](08-local-ai-analyst.md)
