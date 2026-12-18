# syntax=docker/dockerfile:1

ARG NODE_VERSION=22-bookworm-slim
ARG GO_VERSION=1.27-bookworm

# --- Stage 1: Build Vite / React / Tailwind frontend assets ---
FROM node:${NODE_VERSION} AS frontend
WORKDIR /src

COPY package.json package-lock.json ./
RUN npm ci

COPY tsconfig.json vite.config.ts ./
COPY resources ./resources
COPY public ./public
RUN npm run types:check && npm run build

# --- Stage 2: Build Go + native CGO DuckDB binary ---
FROM golang:${GO_VERSION} AS backend
WORKDIR /src

RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=frontend /src/public/build ./public/build

ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown

ENV CGO_ENABLED=1
RUN go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.date=${BUILD_DATE}" \
    -o /out/ducklens .

# --- Stage 3: Minimal runtime image ---
FROM debian:bookworm-slim AS runtime
WORKDIR /app

ARG DUCKLENS_PYTHON_PACKAGES="requests duckdb pandas pyarrow"
ARG DUCKLENS_PIP_INDEX_URL=""
ARG DUCKLENS_PIP_EXTRA_INDEX_URL=""
ARG DUCKLENS_PIP_TRUSTED_HOST=""

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    libstdc++6 \
    python3 \
    python3-venv \
    && python3 -m venv /app/.venv \
    && if [ -n "${DUCKLENS_PYTHON_PACKAGES}" ]; then \
         PIP_ARGS="--no-cache-dir --no-input"; \
         if [ -n "${DUCKLENS_PIP_INDEX_URL}" ]; then PIP_ARGS="${PIP_ARGS} --index-url ${DUCKLENS_PIP_INDEX_URL}"; fi; \
         if [ -n "${DUCKLENS_PIP_EXTRA_INDEX_URL}" ]; then PIP_ARGS="${PIP_ARGS} --extra-index-url ${DUCKLENS_PIP_EXTRA_INDEX_URL}"; fi; \
         if [ -n "${DUCKLENS_PIP_TRUSTED_HOST}" ]; then \
           for h in $(echo "${DUCKLENS_PIP_TRUSTED_HOST}" | tr ',' ' '); do \
             PIP_ARGS="${PIP_ARGS} --trusted-host ${h}"; \
           done; \
         fi; \
         /app/.venv/bin/pip install ${PIP_ARGS} $(echo "${DUCKLENS_PYTHON_PACKAGES}" | tr ',' ' '); \
       fi \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --create-home --shell /bin/bash ducklens

COPY --from=backend /out/ducklens /app/ducklens
COPY --from=frontend /src/public /app/public
COPY storage/demo /app/storage/demo
COPY .env.example /app/.env.example
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh

RUN chmod +x /usr/local/bin/docker-entrypoint.sh \
    && mkdir -p /app/storage/app/private/uploads /app/storage/app/private/workspaces /app/storage/framework/duckdb_tmp /app/storage/logs \
    && chown -R ducklens:ducklens /app

USER ducklens

ENV APP_NAME="DuckLens" \
    APP_ENV=production \
    APP_DEBUG=false \
    SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8002 \
    DATABASE_URL=sqlite:/app/storage/database.sqlite \
    SESSION_DRIVER=database \
    CACHE_STORE=database \
    QUEUE_CONNECTION=sync \
    BROADCAST_CONNECTION=discard \
    INERTIA_SSR=false \
    LOG_CHANNEL=stderr \
    LOG_FORMAT=json \
    LOG_LEVEL=info \
    DUCKLENS_MODE=shared \
    DUCKLENS_ALLOW_REGISTRATION=false \
    DUCKLENS_STORAGE_MODE=local \
    DUCKDB_MEMORY_LIMIT=4GB \
    DUCKDB_TEMP_DIR=/app/storage/framework/duckdb_tmp \
    DUCKDB_MAX_TEMP_SIZE=2GB \
    DUCKDB_WORKSPACES_DIR=/app/storage/app/private/workspaces \
    DUCKDB_MAX_WORKSPACE_MB=1024 \
    DUCKDB_MIN_FREE_DISK_MB=512 \
    DUCKLENS_ENABLE_PYTHON=false \
    DUCKLENS_PYTHON_BIN=/app/.venv/bin/python3 \
    DUCKLENS_SLOW_QUERY_MS=250

EXPOSE 8002

VOLUME ["/app/storage"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD curl -fsS "http://127.0.0.1:${SERVER_PORT}/up" || exit 1

ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
