# ADR-018: Sidecar bravohome-ai, imágenes Docker y pipeline DevSecOps

- **Fecha:** 2026-12-08
- **Estado:** Aceptado
- **Decisores:** @yedi2309

## Contexto

La Fase 9 cierra el producto para desplegarlo: el sidecar opcional de IA (sección 6), las tres imágenes Docker y el `docker-compose.yml` endurecido (secciones 7.3 y 8.5) y el pipeline DevSecOps completo (sección 2.8). También quedaban pendientes los drivers cloud de blobs y colas aplazados en el [ADR-014](014-adjuntos-backups-y-workers.md) y el E2E del sidecar aplazado en el [ADR-017](017-vistas-modulos-y-spa-embebida.md).

La especificación deja abiertas varias decisiones: cómo hace el sidecar que BravoHome acepte peticiones que llegan a través de otro origen, cómo se engancha `inject.js` a una interfaz que no es la de Homebox, qué drivers cloud se incluyen y cómo se prueban sin servicios de pago.

## Opciones Consideradas

1. **Host del proxy:** (a) conservar el `Host` del navegador; (b) reescribirlo como pide la sección 6.1 y enviar `X-Forwarded-Host`, con `BRAVOHOME_OPTIONS_TRUST_PROXY=true` en el backend.
2. **Drivers cloud:** (a) todos los de gocloud.dev; (b) S3, GCS y Azure Blob para blobs, NATS y SQS para colas; (c) ninguno.
3. **Etapas comunes de los Dockerfiles:** (a) un Dockerfile con `--target`; (b) tres ficheros como pide la sección 7.3, con las etapas de build copiadas y una comprobación automática.

## Decisión

Opciones **1b**, **2b** y **3b**, con las reglas siguientes.

### Sidecar `bravohome-ai`

1. **Proxy.** Reescribe `Host` hacia `BRAVOHOME_URL`, quita `accept-encoding` y añade `X-Forwarded-For`, `X-Forwarded-Host` y `X-Forwarded-Proto`, sustituyendo los que envíe el cliente. El HTML sin comprimir de hasta 16 MB recibe `<script src="/__ai/inject.js" defer>` antes de `</head>`, sin `etag` y con `content-length` recalculado. El resto se transmite en streaming. Los WebSocket se puentean con un socket TCP o TLS.
2. **Comprobación de origen.** BravoHome rechaza las mutaciones con cookie cuyo `Origin` no coincide con el host (ADR-012). Detrás del sidecar ese host es `X-Forwarded-Host`, así que el backend necesita `TRUST_PROXY=true`. Como entonces confía en `X-Forwarded-*` de cualquier cliente, el compose publica BravoHome solo en `127.0.0.1:7745` y deja el sidecar (`:7746`) como entrada.
3. **`/__ai/fill`.** Por orden: mismo origen, `Content-Type: application/json`, límite por IP de 10 peticiones por minuto con `Retry-After`, cuerpo de 100 KB como máximo, prompt de 1 a 2000 caracteres y hasta 200 etiquetas de contexto (las comas se sustituyen para que no partan la lista). Después, sesión válida en `GET /api/v1/users/self`, con un timeout de 5 s. Sin `GEMINI_API_KEY` responde 503. Los errores del proveedor se devuelven como un 502 genérico, sin reenviar su cuerpo.
4. **Prompt.** Plantilla literal de la sección 6.1. Las secuencias de dos o más `"` del texto del usuario se reducen a una, y un `"` en un extremo se separa con un espacio, para que no pueda cerrar el delimitador `"""` (OWASP LLM01).
5. **Salida del modelo** (OWASP LLM05). Se toma el primer objeto JSON, aunque venga entre vallas de código. Se eliminan los caracteres de control y se trunca cada campo: nombre 255, descripción 900, de 3 a 6 etiquetas de 64 caracteres. El precio debe ser un número finito entre 0 y 10⁹, redondeado a céntimos. Las URLs deben ser http(s), sin credenciales y de 2048 caracteres como máximo.
6. **Guardia SSRF.** Un `net.BlockList` cubre loopback, RFC 1918, CGNAT, link-local, documentación, multicast, bogons, ULA (incluido `fd00:ec2::254`), Teredo, 6to4 y DNS64/NAT64 (`64:ff9b::/96`, `64:ff9b:1::/48`). Las IPv4 mapeadas en IPv6 se evalúan como IPv4. El `lookup` del agente resuelve todas las direcciones y falla si alguna está bloqueada, así la conexión usa la IP comprobada (sin DNS rebinding). Las redirecciones, como máximo 3, se revalidan una a una.
7. **Foto.** Se prueban hasta 4 `imageUrls` y luego `og:image`/`twitter:image` de hasta 8 páginas. El tamaño debe estar entre 5 KB y 8 MB, el timeout es de 10 s y el formato se decide por bytes mágicos (JPEG, PNG, WebP, GIF, AVIF). Un SVG se rechaza aunque se declare como otro tipo.
8. **`inject.js` sobre la SPA de BravoHome.** El modal de creación expone `#photo-uploader` (prop `inputId` de `PhotoUploader.vue`) y los ids `#item-*`. Los estilos se sirven en `/__ai/inject.css` y las fotos se decodifican con `atob`, porque la CSP de la SPA no admite estilos ni `data:` en `connect-src`. Además de nombre y descripción, se rellenan fabricante, modelo, precio y tienda, ya que la interfaz de BravoHome sí tiene esos campos. El backfill PUT solo completa campos vacíos.
   **Diferencia con la especificación:** de las etiquetas propuestas solo se seleccionan las que ya existen, comparando sin distinguir mayúsculas y por el último tramo de la ruta. Las nuevas se listan en el panel y no se crean. En la SPA, crear una etiqueta abre un diálogo aparte, y crearla sin confirmación sería una escritura disparada por la IA (OWASP LLM01). No se usa ningún sumidero de HTML (`innerHTML`, `eval`…), y un test estático lo comprueba.

### Imágenes y despliegue

9. **Tres Dockerfiles con 5 etapas.** Las etapas 1 a 4 son idénticas y `task docker:check` falla si divergen. El frontend usa `pnpm fetch` (solo el lockfile) y después `pnpm install --offline` para que la caché sobreviva a cambios de código. La variante hardened compila con `BUILD_TAGS=nodynamic` y usa el binario `cmd/healthcheck`, que exige `200` y `title: "BravoHome"` en 3 s y no sigue redirecciones.
10. **Imágenes base fijadas por digest** (`tag@sha256:…`, T1195.002). Dependabot propone las actualizaciones de imágenes, módulos Go, npm y Actions.
11. **Compose endurecido.** `read_only`, `cap_drop: [ALL]`, `no-new-privileges`, `tmpfs` en `/tmp`, `pids_limit`, `mem_limit` y `cpus`, y usuarios `65532` (BravoHome) y `1000` (sidecar). PostgreSQL y Meilisearch van en perfiles opcionales. PostgreSQL recupera solo las capacidades que necesita para arrancar.

### Drivers cloud

12. **Blobs:** `s3://` (AWS, MinIO, R2…), `gs://` y `azblob://`. **Colas:** `nats://`, con el grupo de cola `bravohome-workers` añadido a la suscripción para que varias réplicas se repartan los trabajos, y `awssqs://`, con la misma URL para enviar y recibir. Kafka, RabbitMQ y Google Pub/Sub no se incluyen porque sus URLs de suscripción no se pueden derivar de la del tema. Las credenciales vienen de la cadena estándar de cada proveedor, nunca de la URL.
13. **Pruebas.** Los tests con la etiqueta `cloud` corren en CI contra NATS (servicio) y `gofakes3`, un servidor S3 compatible en Go. MinIO dejó de publicar binarios comunitarios (HTTP 410).

### Pipeline

14. **CI** (`.github/workflows/ci.yml`). Por bloques:
    - Comprobaciones básicas: gitleaks, Taskfile, `docker:check` y `compose config`.
    - Backend: golangci-lint con gosec y también con las etiquetas `cloud` y `meilisearch`, govulncheck, tests con `-race` contra SQLite, PostgreSQL y Meilisearch, y build `nodynamic`.
    - Pruebas adicionales: drivers cloud, fuzzing de 60 s por objetivo en matriz, Semgrep (OWASP Go/TS/JS/Node/Dockerfile/secrets), `pnpm audit --audit-level=high`, `node:test` del sidecar y E2E con el sidecar.
    - Imágenes: las 4 imágenes pasan Trivy (falla con HIGH/CRITICAL), Syft (CycloneDX + SPDX) y un smoke test con raíz de solo lectura, sin capacidades, usuario 65532 y sin shell en la hardened. Hay además un build para amd64, arm64 y arm/v7.
    - DAST: ZAP baseline y API scan con `tests/security/zap/rules.tsv`.
    - Publicación, solo en `main`: GHCR con provenance SLSA y SBOM de BuildKit, firma Cosign keyless, atestación CycloneDX y verificación de la firma.

## Justificación

- El proxy con `X-Forwarded-Host` sigue la especificación y mantiene la comprobación de origen del ADR-012. Conservar el `Host` del navegador también habría funcionado, pero rompe instalaciones con hosts virtuales.
- Validar en el sidecar lo mismo que en `ai-lookup` del backend aplica la regla 9 de `AGENT.md`: misma guardia SSRF y misma validación de salida.
- Copiar las etapas en tres ficheros y comprobarlas automáticamente cumple la sección 7.3 sin el riesgo de que diverjan.

## Consecuencias

### Positivas

- `docker compose up` deja BravoHome y el sidecar endurecidos (RNF-15). Las imágenes se escanean, se firman y llevan SBOM (RNF-14).
- RNF-10 queda cubierto: build `CGO_ENABLED=0` para amd64, arm64 y arm/v7.
- 43 tests `node:test` del sidecar y un E2E (`sidecar.spec.ts`) que comprueba `inject.js` contra el modal real: 11/11 E2E en verde con el binario y el sidecar.

### Observación

- Una ruta inexistente de la SPA (por ejemplo `/login`) muestra la página de error de Nuxt, que intenta ejecutar un script en línea que la CSP bloquea. Pasa igual con y sin el sidecar y no afecta a las rutas reales; queda para revisarlo en la Fase 10.

### Negativas

- Los SDK de AWS, Google Cloud y Azure aumentan el binario de unos 74 MB a unos 100 MB.
- Con `TRUST_PROXY=true`, publicar `:7745` en la red permitiría falsificar `X-Forwarded-For` (límites por IP). El compose lo evita y el README lo advierte. Una lista de proxies de confianza por CIDR queda como mejora.
- NATS core no persiste mensajes: un trabajo encolado sin ninguna réplica escuchando se pierde. Igual que con `mem://`, las suscripciones se abren al arrancar.
- En esta máquina el motor Docker no arranca, así que el gate de contenedores (build, Trivy, healthcheck, ZAP) solo se verifica en CI.

## Adenda: despliegue en Synology DSM

Con el proxy inverso de DSM delante del sidecar, este recibía todo desde el gateway de Docker y por HTTP. Por eso enviaba siempre `X-Forwarded-Proto: http`, y las cookies salían sin `Secure`. Además usaba la IP del gateway para el `X-Forwarded-For` y para su rate limit, así que todos los clientes compartían un mismo límite de login. La nueva variable `TRUST_PROXY`, desactivada por defecto, hace que el sidecar tome la entrada más a la derecha de `X-Forwarded-For` y el `X-Forwarded-Proto` del proxy anterior. Solo es segura si el puerto del sidecar está publicado en `127.0.0.1`, como hace `deploy/synology/portainer-stack.yml`. El stack de Synology quita `cpus:`, porque el kernel de DSM no admite CFS quota.

## Referencias

- Especificación, secciones 2.7, 2.8, 6, 7.2, 7.3, 8.1, 8.3 y 8.5.
- [ADR-007](007-ia-gemini-vision-y-sidecar.md), [ADR-012](012-autenticacion-y-middleware.md), [ADR-014](014-adjuntos-backups-y-workers.md), [ADR-015](015-etiquetas-e-integraciones-externas.md) y [ADR-017](017-vistas-modulos-y-spa-embebida.md).
