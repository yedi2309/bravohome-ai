# syntax=docker/dockerfile:1.7
# =============================================================================
# Etapas de compilación comunes a Dockerfile, Dockerfile.rootless y
# Dockerfile.hardened (sección 7.3). Las etapas 1-4 deben ser idénticas en los
# tres ficheros: `task docker:check` lo comprueba. Contexto de build: raíz del repositorio.
#
#   docker buildx build -f docker/Dockerfile.hardened \
#     --platform linux/amd64,linux/arm64,linux/arm/v7 \
#     --build-arg VERSION=$(git describe --tags --always) \
#     --build-arg COMMIT=$(git rev-parse --short HEAD) \
#     --build-arg BUILD_TIME=$(date -u +%Y-%m-%dT%H:%M:%SZ) .
#
# Imágenes base fijadas por digest (MITRE T1195.002); Dependabot
# (.github/dependabot.yml) propone las actualizaciones.
# =============================================================================
ARG NODE_IMAGE=node:22-alpine@sha256:4e5e4d771c83a7427bf92fa7706b43a3bb0e0374ff2583319a4af2e46e05e694
ARG GO_IMAGE=golang:1.27-alpine@sha256:d2a2953d97dbb8118f3cb2bb1e6984f85449b4439aca1be3a0882f2df21af8c3
# Etiquetas de compilación Go (la variante hardened usa nodynamic).
ARG BUILD_TAGS=""

# --- 1. frontend-dependencies: descarga del lockfile (solo pnpm-lock.yaml) ---
FROM --platform=$BUILDPLATFORM ${NODE_IMAGE} AS frontend-dependencies
WORKDIR /src/frontend
RUN corepack enable && corepack prepare pnpm@10.28.0 --activate
COPY frontend/pnpm-lock.yaml frontend/.npmrc ./
RUN --mount=type=cache,id=pnpm-store,target=/root/.local/share/pnpm/store \
    pnpm fetch --frozen-lockfile

# --- 2. frontend-builder: nuxt generate -> .output/public ------------------
FROM frontend-dependencies AS frontend-builder
COPY frontend/ ./
RUN --mount=type=cache,id=pnpm-store,target=/root/.local/share/pnpm/store \
    pnpm install --offline --frozen-lockfile && pnpm build

# --- 3. builder-dependencies: módulos Go cacheados por go.mod/go.sum -------
FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS builder-dependencies
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download && go mod verify

# --- 4. builder: binario estático con la SPA embebida ----------------------
FROM builder-dependencies AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG TARGETVARIANT=""
ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_TIME=unknown
ARG BUILD_TAGS
COPY backend/ ./
COPY --from=frontend-builder /src/frontend/.output/public/ ./internal/adapters/inbound/http/static/public/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    export CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" GOARM="${TARGETVARIANT#v}" && \
    go build -trimpath -tags "$BUILD_TAGS" \
      -ldflags "-s -w -X main.version=$VERSION -X main.commit=$COMMIT -X main.buildTime=$BUILD_TIME" \
      -o /out/bravohome ./cmd/bravohome && \
    go build -trimpath -ldflags "-s -w" -o /out/healthcheck ./cmd/healthcheck && \
    mkdir -p /out/data

# === runtime ==================================================================
# Imagen estándar: Alpine con wget (healthcheck), mosquitto-clients (avisos
# MQTT desde PRINT_COMMAND o scripts) y las librerías que gen2brain carga
# dinámicamente si existen (AVIF, HEIC, JPEG XL, WebP más rápidos).
FROM alpine:3@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc AS runtime
# apk upgrade: parches de seguridad de Alpine (p. ej. busybox) sin esperar a un
# digest nuevo de la imagen base.
RUN apk upgrade --no-cache && \
    apk add --no-cache ca-certificates tzdata wget mosquitto-clients libwebp libavif libheif libjxl
WORKDIR /app
COPY --from=builder /out/bravohome /app/bravohome
COPY --from=builder /out/data /data
ENV BRAVOHOME_MODE=production \
    BRAVOHOME_WEB_PORT=7745 \
    BRAVOHOME_LOG_FORMAT=json \
    BRAVOHOME_DATABASE_SQLITE_PATH="/data/bravohome.db?_pragma=busy_timeout=999&_pragma=journal_mode=WAL&_fk=1&_time_format=sqlite" \
    BRAVOHOME_STORAGE_CONN_STRING=file:/// \
    BRAVOHOME_STORAGE_PREFIX_PATH=data
VOLUME ["/data"]
EXPOSE 7745
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD wget -q -T 3 -O /dev/null http://localhost:7745/api/v1/status || exit 1
# Variante root a propósito (compatibilidad con volúmenes existentes); sin root:
# Dockerfile.rootless o Dockerfile.hardened, que usa docker-compose.yml (ADR-018).
# nosemgrep: dockerfile.security.missing-user-entrypoint.missing-user-entrypoint
ENTRYPOINT ["/app/bravohome"]
