# Playwright E2E Smoke Suite

Optional browser end-to-end smoke tests for the DuckLens Workbench.

`@playwright/test` is intentionally **not** installed in `devDependencies` so default `npm ci`, Vitest unit tests (`npm test`), and standalone builds remain fast and free of browser downloads.

## Setup (One-Time, Optional)

```bash
npm install -D @playwright/test
npx playwright install chromium
```

## Running

Start a local DuckLens server (defaults to `http://127.0.0.1:8080`), then run:

```bash
npm run test:e2e
```

To target a different server or existing account:

```bash
PLAYWRIGHT_BASE_URL=http://127.0.0.1:8080 \
E2E_EMAIL=user@example.com \
E2E_PASSWORD=your-password \
npm run test:e2e
```

If `E2E_EMAIL` and `E2E_PASSWORD` are omitted, the smoke test registers a disposable user via `/register` (requires registration to be enabled on the target server).

## Covered Flows

- Auth pages (`/login` and `/register`) and Workbench load
- Global drag-and-drop overlay visibility (`dragenter` / `dragleave`)
- Instant Run toggle (`aria-pressed` state transition)
- Embedded `TerminalDrawer` toggle and `.help` / `.tables` meta-commands
- Data Contracts tab (ODCS v3 YAML editor and `Run Checks` action)
- AI Analyst drawer open and provider configuration (`Ollama`, `llama.cpp`, `BYOK`, privacy banner, memory-only API key field)
