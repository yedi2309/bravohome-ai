# BravoHome

[![Open in GitHub Codespaces](https://github.com/codespaces/badge.svg)](https://codespaces.new/yedi2309/bravohome-ai?quickstart=1)

> **Máster en Desarrollo de Software con IA E.2 — Trabajo Fin de Máster**
> **Autor:** Carlos Bravo Catalá
> **Repositorio:** [github.com/yedi2309/bravohome-ai](https://github.com/yedi2309/bravohome-ai)
> **Estado:** Fase 10 completada: aceptación final con los gates de la sección 9.10 verificados en local, salvo los que necesitan Docker (ver [resultados](#9-resultados-de-la-verificación-final)).

---

## 1. Descripción General del Proyecto

- **Visión general.** BravoHome es un sistema auto-hospedable de gestión de inventario doméstico y profesional. Permite catalogar artículos y ubicaciones, adjuntar fotos y documentos, imprimir etiquetas con QR y controlar garantías y mantenimientos. Varias personas pueden compartir una misma colección (multi-tenant).
- **Propuesta de valor.** Se distribuye como un único binario Go con la interfaz web embebida, sin servicios obligatorios adicionales. La IA (Google Gemini y Cloud Vision) rellena la ficha de un producto a partir de una descripción o una foto. La seguridad se diseña desde el inicio siguiendo OWASP, NIST y MITRE ATT&CK.
- **Alcance del MVP.**
  - Autenticación local y OIDC, colecciones, miembros, invitaciones y API keys.
  - Inventario unificado de artículos y ubicaciones con jerarquía, etiquetas, campos personalizados, búsqueda y plantillas.
  - Adjuntos con miniaturas, importación y exportación CSV, backups ZIP.
  - Editor visual de etiquetas, impresión PDF/PNG y Bluetooth (Supvan T50M Pro).
  - Catalogación asistida por IA y escáner de códigos QR, de barras y en realidad aumentada.
  - Sidecar opcional `bravohome-ai` que añade IA a una instalación existente.

---

## 2. Stack Tecnológico Utilizado

| Área | Tecnología |
|---|---|
| **Backend** | Go 1.27, Chi v5, Ent ORM, Goose, OpenTelemetry, zerolog |
| **Persistencia** | SQLite3 (modernc, WAL, sin CGO) o PostgreSQL 16+ (pgx v5) |
| **Búsqueda** | Motor SQL nativo o Meilisearch |
| **Almacenamiento y eventos** | gocloud.dev: blobs en disco, memoria, S3 (o compatible), GCS y Azure Blob; colas en memoria, NATS y SQS ([ADR-014](docs/adr/014-adjuntos-backups-y-workers.md), [ADR-018](docs/adr/018-sidecar-docker-y-devsecops.md)) |
| **Ficheros y notificaciones** | BLAKE3, miniaturas sin CGO (JPEG, PNG, WebP, AVIF, HEIC, JPEG XL), Shoutrrr y SMTP |
| **Etiquetas** | Render de Fabric.js a PNG y PDF (fpdf), 7 formatos de código (boombuler/barcode), QR con logo e impresión por comando sin shell ([ADR-015](docs/adr/015-etiquetas-e-integraciones-externas.md)) |
| **Frontend** | Nuxt 4 (SPA), Vue 3.5, Pinia, Tailwind CSS, shadcn-vue / Reka UI, vue-i18n (ICU), PWA, Fabric.js v7 |
| **Contrato API** | OpenAPI 3.1 (swag v2) normalizado y tipos TypeScript generados por `typegen`; Swagger UI en `/swagger/` ([ADR-016](docs/adr/016-openapi-y-base-del-frontend.md)) |
| **Diseño** | Apple Liquid Glass (iOS 26 / macOS Tahoe): Light Glass, Dark Glass y 29 temas HSL, todos con contraste WCAG AA verificado |
| **IA** | Google Gemini (con Google Search) y Google Cloud Vision |
| **Sidecar** | Node.js 22 sin dependencias: proxy HTTP/WS con inyección de `inject.js` y guardia SSRF propia |
| **Testing y calidad** | `go test` con `-race`, fuzzing e inyección de fallos SQL, Vitest, Playwright, golangci-lint (gosec), Semgrep. Matriz de [trazabilidad](docs/traceability.md) validada por test |
| **DevSecOps** | Docker multi-stage (distroless), GitHub Actions, gitleaks, govulncheck, Syft, Trivy, Cosign, OWASP ZAP |

Las decisiones de stack están justificadas en [docs/adr/](docs/adr/README.md).

---

## 3. Instalación y Ejecución Local

### Prueba rápida en el navegador (GitHub Codespaces)

La forma más sencilla de probar BravoHome, sin instalar nada:

1. Pulsa la insignia **Open in GitHub Codespaces** del principio de este README (o **Code → Codespaces → Create codespace on main**).
2. Espera a que termine la preparación. La primera vez se compilan las imágenes Docker, unos 5-10 minutos. No hay que ejecutar nada: al terminar se abre una terminal `bravohome` con la URL de la aplicación.
3. Abre esa URL (o la pestaña **Ports** → puerto **7746** → icono del globo).
4. Inicia sesión con `demo@example.com` / `demodemo`. La colección demo incluye 6 artículos de ejemplo.

La aplicación arranca en español, con euros y el tema Dark Glass. Para usar la IA, cada usuario introduce su propia API key de **Gemini**, **Anthropic** u **OpenAI** (y, opcionalmente, **Google Cloud Vision**) en **Perfil → Inteligencia artificial**. Las claves se guardan cifradas y no se vuelven a mostrar ([ADR-021](docs/adr/021-claves-ia-por-usuario.md)).

El codespace genera un `.env` de demostración y compila las imágenes al crearse (`.devcontainer/setup.sh`), levanta la pila en cada arranque (`.devcontainer/start.sh`) y muestra la URL al abrirse (`.devcontainer/status.sh`). Opcionalmente, el secreto de Codespaces `GEMINI_API_KEY` activa una IA del servidor para quien no tenga clave propia.

### Requisitos previos

- Go 1.27 o superior.
- Node.js 22 o superior y pnpm 10.
- Docker y Docker Compose.
- [Task](https://taskfile.dev) como ejecutor de tareas.

### Pasos de configuración

1. **Clonar el repositorio.**
   ```bash
   git clone https://github.com/yedi2309/bravohome-ai.git
   cd bravohome-ai
   ```
2. **Instalar herramientas y activar los hooks de git.**
   ```bash
   go install github.com/go-task/task/v3/cmd/task@latest
   task setup
   ```
3. **Configurar las variables de entorno.** `BRAVOHOME_AUTH_API_KEY_PEPPER` es obligatoria y debe tener al menos 32 bytes.
   ```bash
   cp .env.example .env
   openssl rand -base64 48   # valor para BRAVOHOME_AUTH_API_KEY_PEPPER
   ```
4. **Instalar dependencias del frontend.**
   ```bash
   task ui:install
   ```
5. **Ejecutar en modo desarrollo.** El backend escucha en `:7745` y Nuxt redirige `/api` hacia él.
   ```bash
   task go:run
   task ui:dev
   ```
6. **Levantar la pila completa con Docker.** BravoHome queda en `127.0.0.1:7745` y el sidecar de IA, que es la entrada para los navegadores, en `:7746`. Añade `GEMINI_API_KEY` al `.env` para activar el botón de IA del sidecar.
   ```bash
   task docker:up      # docker compose up -d --build (imagen hardened distroless)
   docker compose --profile postgres --profile meilisearch up -d   # opcional
   ```
   Sin el sidecar, publica `7745:7745` y pon `BRAVOHOME_OPTIONS_TRUST_PROXY=false`: con `true` el backend confía en `X-Forwarded-*` y no debe quedar expuesto sin proxy ([ADR-018](docs/adr/018-sidecar-docker-y-devsecops.md)).

### Ejecución de pruebas

```bash
task go:test        # unitarias e integración del backend (-race si hay CGO) con cobertura
task go:test:arch   # regla de dependencias de Clean Architecture y trazabilidad de requisitos
task go:cover:core  # cobertura de dominio + casos de uso (falla por debajo del 85 %)
task db:postgres    # PostgreSQL 16 local sin Docker (en otra terminal)
task go:test:postgres  # persistencia contra SQLite y PostgreSQL
task go:fuzz        # fuzzing corto de CSV, ZIP, EXIF, remapeo de backups y otros parsers
task generate       # Ent -> OpenAPI (swag v2) -> data-contracts.ts
task generate:check # falla si el contrato OpenAPI o los tipos TS están desactualizados
task ui:check       # typecheck, lint (regla de capas) y Vitest del frontend
task test:ci        # gate completo de CI en local
task build          # SPA (nuxt generate) + binario único con la SPA embebida
task test:e2e       # Playwright E2E (BRAVOHOME_E2E_URL o BRAVOHOME_E2E_BINARY; instancia sin modo demo)
task ai:test        # node:test del sidecar bravohome-ai
task go:test:cloud  # drivers S3 y NATS (BRAVOHOME_TEST_S3_URL, NATS_SERVER_URL)
task docker:check   # las etapas de build de los 3 Dockerfiles son idénticas
task docker:build   # imagen local (VARIANT=hardened|rootless|standard)
task docker:scan    # Trivy HIGH/CRITICAL + SBOM Syft de la imagen hardened
```

El pipeline de CI (`.github/workflows/ci.yml`) añade Semgrep, fuzzing de 60 s por objetivo, `pnpm audit`, Trivy de las 4 imágenes, build amd64/arm64/arm/v7, OWASP ZAP (baseline y API) y, en `main`, la publicación en GHCR con firma Cosign, SBOM y provenance SLSA.

### Notas para el entorno de desarrollo

- **Carpetas sincronizadas.** Si el repositorio está dentro de Synology Drive, OneDrive o similar, excluye `node_modules`, `.data` y los binarios de la sincronización. Regenerar código en una carpeta sincronizada llegó a dejar ficheros rellenos de bytes NUL; `task db:generate` regenera desde cero y un test lo detecta. Por el mismo motivo `frontend/.npmrc` usa `node-linker=hoisted`: con las junctions de pnpm, `vue-tsc` tardaba 7 minutos en lugar de 2 segundos ([ADR-016](docs/adr/016-openapi-y-base-del-frontend.md)).
- **PostgreSQL sin Docker.** `task db:postgres` arranca un PostgreSQL 16 local con los binarios oficiales. Los tests de persistencia lo usan si `BRAVOHOME_TEST_POSTGRES_DSN` está definida.
- **Detector de carreras.** `-race` necesita CGO y un compilador C. Sin ellos, `task go:test` lo omite y avisa; en CI siempre se ejecuta.

---

## 4. Estructura de Arquitectura del Proyecto

El proyecto aplica **Clean Architecture**. Las dependencias apuntan siempre hacia dentro: infraestructura, adaptadores, aplicación y dominio. La plantilla del TFM usa un único `src/`; aquí sus capas se repiten dentro de cada componente.

| Capa de la plantilla | Backend (Go) | Frontend (Nuxt) |
|---|---|---|
| `domain` | `backend/internal/domain` | `frontend/domain` |
| `application` | `backend/internal/application` | `frontend/application` |
| `infrastructure` | `backend/internal/adapters`, `backend/internal/infrastructure` | `frontend/adapters`, `frontend/ui` |
| `composition` | `backend/cmd/bravohome/main.go` | `frontend/nuxt.config.ts` y plugins |
| `shared` | `backend/internal/shared` | `frontend/shared` |

```text
bravohome-ai/
├── backend/        API Go, binario único con la SPA embebida
├── frontend/       SPA Nuxt 4
├── bravohome-ai/   Sidecar opcional de IA (Node 22)
├── docker/         Dockerfiles standard, rootless y hardened
├── docs/           ADRs, historias de usuario, diseño técnico y modelo de amenazas
└── tests/          Integración, E2E y seguridad
```

El diseño completo, con diagramas UML, está en [docs/design-doc.md](docs/design-doc.md).

---

## 5. Funcionalidades Principales

- **Inventario unificado.** Artículos y ubicaciones comparten modelo, con jerarquía padre/hijo, override de ubicación, etiquetas jerárquicas y Asset IDs (`000-001`).
- **Catalogación con IA.** "Get info with AI" busca el producto con Gemini y Google Search. "Picture to AI" lo identifica a partir de una foto con Cloud Vision. Siempre hay revisión humana antes de guardar.
- **Etiquetado.** Editor visual Fabric.js a escala física, 17 placeholders, 7 formatos de código de barras, impresión PDF/PNG, por comando y por Bluetooth.
- **Colaboración en tiempo real.** Las colecciones se comparten con roles `owner` y `user`, y los cambios se propagan por WebSocket.
- **Adjuntos.** Fotos, manuales, garantías y recibos deduplicados por contenido (BLAKE3), con miniaturas que respetan la orientación EXIF. Solo las imágenes y los PDF se muestran en el navegador; el resto se descarga.
- **Datos portables.** Importación y exportación CSV `BH.*` protegida contra *formula injection*, lista de materiales valorada y backups ZIP restaurables en otra colección, con defensas contra Zip Slip y Zip Bomb.
- **Mantenimiento.** Tareas programadas con notificaciones diarias a las 08:00 vía Shoutrrr (con protección SSRF) y acciones de mantenimiento de la colección, incluido el borrado total (solo el propietario).

Los requisitos detallados están en [docs/user-stories.md](docs/user-stories.md).

---

## 6. Credenciales de Prueba (Login)

Con `BRAVOHOME_DEMO=true`, el servidor crea una colección de ejemplo al arrancar.

| Rol | Email | Contraseña |
|---|---|---|
| Propietario (`owner`) | `demo@example.com` | valor de `BRAVOHOME_DEMO_PASSWORD` (por defecto `demodemo`) |
| Usuario estándar (`user`) | [EMAIL_USER_PRUEBA] | [PASSWORD_USER_PRUEBA] |

---

## 7. Enlaces y Recursos Obligatorios del TFM

- 🌐 **Aplicación desplegada:** [URL_APLICACION_DESPLEGADA]
- 📊 **Presentación:** [URL_PRESENTACION_SLIDES]
- 🎥 **Vídeo demostrativo:** [URL_VIDEO_DEMOSTRATIVO]

---

## 8. Estado del Proyecto por Fases

| Fase | Contenido | Estado |
|---|---|---|
| 0 | Estructura TFM, documentación base y herramientas | ✅ Completada |
| 1 | Dominio y puertos | ✅ Completada |
| 2 | Persistencia y migraciones duales | ✅ Completada |
| 3 | Seguridad, configuración, multi-tenancy y auditoría | ✅ Completada |
| 4 | Casos de uso core, búsqueda dual y tiempo real | ✅ Completada |
| 5 | Adjuntos, CSV, backups ZIP y workers | ✅ Completada |
| 6 | Etiquetas e integraciones externas | ✅ Completada |
| 7 | OpenAPI y base del frontend | ✅ Completada |
| 8 | Vistas y módulos especializados | ✅ Completada |
| 9 | Sidecar, Docker y DevSecOps | ✅ Completada |
| 10 | Aceptación final y entregables | ✅ Completada |

Seguridad: ver [SECURITY.md](SECURITY.md) y [docs/threat-model.md](docs/threat-model.md).

---

## 9. Resultados de la Verificación Final

Checklist de la sección 9.10 de la especificación, ejecutada el 8 de diciembre de 2026. Las decisiones y los defectos corregidos durante la verificación están en el [ADR-019](docs/adr/019-aceptacion-final.md).

| Criterio | Resultado | Evidencia |
|---|---|---|
| Clean Architecture | ✅ | `TestDependencyRule`: 0 imports externos en `internal/domain` y ningún adaptador de entrada importa Ent ni `database/sql`. Regla de capas del frontend en ESLint y `architecture.spec.ts`. |
| Build y runtime | ✅ en local, 🟡 imagen | `CGO_ENABLED=0` compila el binario único con la SPA embebida, y `GET /api/v1/status` devuelve `"title":"BravoHome"`. El healthcheck de `Dockerfile.hardened` (65532, rootfs de solo lectura) se comprueba en el job `images` de CI. |
| Calidad funcional | ✅ (`-race` en CI) | Suite Go completa en verde (SQLite y PostgreSQL), 516 tests Vitest, 43 tests `node:test` y 15 E2E Playwright (login, editor de etiquetas, wipe inventory, sidecar, revisión visual y Liquid Glass). Cobertura de dominio y casos de uso: **87,7 %** (dominio 99,0 %, casos de uso 83,4 %). |
| Seguridad OWASP / NIST / MITRE | ✅ | Barrido BOLA de las 45 operaciones con parámetros, SSRF (DNS64, metadatos cloud) en notifiers, IA y sidecar, Zip Slip, SVG XSS, CSV injection, API keys rechazadas por cookie o query, arranque bloqueado con pepper corto, eventos de auditoría y unos 1.000 fallos de base de datos inyectados sin fugas ni pánicos. |
| UI/UX Liquid Glass | ✅ | `liquid-glass.spec.ts` mide en escritorio y Pixel 7, en Light y Dark Glass: blur 24px + saturate 180 %, borde especular de 1px, squircles, dock en píldora con cápsula iluminada, `#111111`/`#FFFFFF`, curva de resorte con `scale(1.02)` y tema aplicado antes de pintar. |
| DevSecOps | ✅ en local, 🟡 imagen | gitleaks (0), golangci-lint/gosec (0), govulncheck (0), Semgrep (0 de 65), `pnpm audit` (0 HIGH/CRITICAL, 2 moderadas) y fuzzing. Trivy, SBOM Syft, Cosign y OWASP ZAP se ejecutan en CI sobre las imágenes. |

**Pendiente:** la máquina de desarrollo no tenía el motor de Docker disponible. Trivy, Syft, el smoke test de las imágenes y OWASP ZAP quedan a la espera de la primera ejecución del CI con estos cambios.

