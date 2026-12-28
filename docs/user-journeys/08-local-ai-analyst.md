# Journey 8: Local AI Analyst & Fix with AI

**Goal:** Enable DuckLens's opt-in AI Analyst using a local **Ollama** or **llama.cpp** server (or an external **BYOK** HTTPS endpoint), keep row data private by default, inspect sandboxed tool calls, and fix failing SQL in one click.

---

## Step 1: Open the AI Analyst & Pick a Provider

Click **AI Analyst** in the Workbench header to open the drawer. The AI Analyst is **disabled until you send a message**—DuckLens never contacts an LLM on startup or in the background.

Click the settings gear icon inside the drawer to choose a provider:

| Provider | Default Base URL | Default Model | Network Policy |
| :--- | :--- | :--- | :--- |
| **Ollama** | `http://127.0.0.1:11434/v1` | `llama3.1` | Strictly loopback only (`127.0.0.1`, `localhost`, `::1`) |
| **llama.cpp** | `http://127.0.0.1:8080/v1` | `local-model` | Strictly loopback only (`127.0.0.1`, `localhost`, `::1`) |
| **BYOK** | `https://api.openai.com/v1` | `gpt-4o-mini` | Requires `https://`, `api_key`, and `model`; SSRF-guarded via `services.ValidateExternalURL` |

### Quick Local Setup With Ollama
```bash
ollama pull llama3.1
ollama serve
```
No API key is required for Ollama or llama.cpp. Requests go to `POST /workspaces/{workspace}/ai/chat` and stay strictly on your loopback interface.

---

## Step 2: Privacy & Zero-Row-Egress Defaults

DuckLens is designed so raw table rows never leave your machine unless you explicitly opt in:

- **Schema-only by default (`allow_row_data: false`):**
  - `run_sql` withholds the `rows` array and returns only column names/types, `row_count`, `truncated`, and `duration_ms`.
  - `summarize_source` strips sample `TopValues`, `Min`, and `Max` values.
  - The status banner shows `Local loopback only · zero external egress` for local providers, or `BYOK active · schema only (row data withheld)` for BYOK.
- **Opt-in row samples:** Check **Allow bounded row samples in tool results (opt-in)** in AI settings only if you want bounded query rows and sample stats shared with the configured model.
- **Memory-only API keys:** BYOK API keys are sent per request and **never** persisted to `localStorage`, disk, or backend logs. Only `provider`, `base_url`, `model`, and `allow_row_data` are saved in `localStorage` under `ducklens.ai.config`.

---

## Step 3: Understand Sandboxed Tool Calls

During a turn, the AI Analyst can invoke up to **4 tool-call iterations** against your active workspace:

| Tool | What It Does | Safety Guardrail |
| :--- | :--- | :--- |
| `describe_sources` | Lists attached sources and workspace tables with column names and types | Metadata only — never reads row data |
| `summarize_source` | Computes column statistics (`target_type`: `source` \| `workspace_table`, `name`, `schema`, `sample_percent`) | Strips `TopValues`/`Min`/`Max` when `allow_row_data` is `false` |
| `run_sql` | Runs a single read-only DuckDB query | Only `SELECT`, `WITH`, `DESCRIBE`, `SUMMARIZE`, `SHOW`, `EXPLAIN`, `TABLE`, `VALUES`; sandbox-validated; default **50 rows**, hard cap **200 rows** |
| `create_chart` | Runs a read-only aggregation query (max 200 rows) and renders an inline chart preview (`bar`, `line`, `area`, `scatter`, `kpi`) | Includes a **Load SQL** button to inspect the backing query |

Expand the **`N tool call(s)`** trace under any assistant reply to inspect the exact tool arguments and JSON results. Use **Apply SQL** or **Apply & Run** on suggested SQL blocks to load them into your editor.

---

## Step 4: Fix Failing Queries With One Click

Whenever a SQL query returns an error in the Workbench:
1. Click **Fix with AI** in the error banner.
2. DuckLens opens the AI Analyst drawer and calls `POST /workspaces/{workspace}/ai/fix-sql` with your active SQL and the DuckDB error message.
3. Review the explanation and suggested SQL, then click **Apply SQL** (or **Apply & Run**).

**Back to index:** [DuckLens Onboarding & User Journeys](README.md)
