# docker

Imágenes multi-stage de BravoHome (sección 7.3, [ADR-018](../docs/adr/018-sidecar-docker-y-devsecops.md)). El contexto de build es la raíz del repositorio.

| Fichero | Imagen final | Usuario | Healthcheck |
|---|---|---|---|
| `Dockerfile` | `alpine:3` + `wget`, `mosquitto-clients`, `libwebp`, `libavif`, `libheif`, `libjxl` | root | `wget /api/v1/status` |
| `Dockerfile.rootless` | igual que la estándar | `65532:65532` | `wget /api/v1/status` |
| `Dockerfile.hardened` | `gcr.io/distroless/static:nonroot`, binario con `-tags nodynamic` | `65532:65532` | `/app/healthcheck` (Go, 3 s) |

Las etapas 1-4 (`frontend-dependencies`, `frontend-builder`, `builder-dependencies`, `builder`) son idénticas en los tres ficheros; `task docker:check` falla si divergen.

```bash
task docker:build                     # imagen hardened local (bravohome:local)
docker buildx build -f docker/Dockerfile.hardened --platform linux/amd64,linux/arm64,linux/arm/v7 .
```

Los datos (SQLite, adjuntos, exports) viven en el volumen `/data`. La raíz del contenedor puede ser de solo lectura: el único otro punto de escritura es `/tmp` (tmpfs en `docker-compose.yml`).
