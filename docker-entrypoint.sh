#!/usr/bin/env bash
set -euo pipefail

mkdir -p /app/storage/app/private/uploads /app/storage/app/private/workspaces /app/storage/framework/duckdb_tmp /app/storage/logs

# Ensure a stable APP_KEY exists if one wasn't supplied via environment variables.
if [[ -z "${APP_KEY:-}" ]]; then
  KEY_FILE="/app/storage/.app_key"
  if [[ -f "$KEY_FILE" ]]; then
    export APP_KEY="$(cat "$KEY_FILE")"
  else
    export APP_KEY="base64:$(head -c 32 /dev/urandom | base64 | tr -d '\n')"
    printf '%s' "$APP_KEY" > "$KEY_FILE"
    chmod 600 "$KEY_FILE"
    echo "[ducklens] Generated APP_KEY and saved to $KEY_FILE (set APP_KEY env var in production)." >&2
  fi
fi

/app/ducklens migrate --force
exec /app/ducklens serve
