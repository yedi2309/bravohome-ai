# Identidad y Reglas del Agente (`AGENT.md`)

Memoria central para agentes de IA y copilotos que trabajen en este repositorio. Léela entera antes de modificar código.

## Alcance del Proyecto

Este repositorio contiene el TFM **BravoHome**: inventario doméstico y profesional multi-colección, desarrollado con **Clean Architecture**, **TDD** y **Docs as Code**. Se distribuye como un binario Go único con la SPA Nuxt embebida (`//go:embed`) y un sidecar opcional de IA en Node.js (`bravohome-ai/`).

- **Especificación maestra:** `docs/especificacion.md` (copia literal, no se edita).
- **Diseño técnico vivo:** `docs/design-doc.md`, con decisiones en `docs/adr/`.
- **Requisitos:** `docs/user-stories.md`. **Amenazas:** `docs/threat-model.md`.
- **Plan de fases:** `../plan.md`, fuera del repositorio. El estado de cada fase está en la tabla del `README.md`.

## Stack Tecnológico y Versiones

- **Backend:** Go 1.27 (`CGO_ENABLED=0`), Chi v5, Ent v0.14, Goose v3, validator v10, zerolog, OpenTelemetry.
- **Ficheros y trabajos:** gocloud.dev (blob `file`/`mem`/`s3`/`gs`/`azblob`, PubSub `mem`/`nats`/`awssqs`), BLAKE3 (`zeebo/blake3`), `x/image` y `gen2brain` (AVIF, HEIC, JPEG XL sin CGO), Shoutrrr 0.26 y `net/smtp`.
- **Base de datos:** SQLite3 (`modernc.org/sqlite`, WAL, `bh_fold`) y PostgreSQL (`pgx/v5`), siempre ambas.
- **Frontend:** Nuxt 4.7 (`ssr: false`), Vue 3.5, Vue Router 5 (el de Nuxt), Pinia 3, Tailwind 3.4, shadcn-vue 2.2 / Reka UI 2.7, vue-i18n 11 + intl-messageformat, @vite-pwa/nuxt, TypeScript 5.9, pnpm 10.28.
- **Contrato API:** swag v2 (OpenAPI 3.1) + `backend/cmd/tools/typegen`.
- **Sidecar:** Node 22 Alpine sin dependencias npm.
- **Tests:** `go test -race` + fuzzing e inyección de fallos SQL, Vitest 4, Playwright, `node:test`.
- **Tareas:** `Taskfile.yml` (`task --list`).

## Reglas Obligatorias de Arquitectura

1. **Regla de dependencias.** El código depende siempre hacia dentro: `infrastructure` → `adapters` → `application` → `domain`. En el frontend: `ui` → `adapters` → `application` → `domain`.
2. **Dominio puro.** `backend/internal/domain` solo importa la librería estándar de Go. Nunca `ent`, `chi`, `net/http`, `database/sql`, `gocloud.dev`, `melody`, `shoutrrr` ni `zerolog`. Un test de arquitectura lo verifica.
3. **Puertos en aplicación.** `backend/internal/application/ports/in` y `ports/out` definen todas las interfaces, incluido `UnitOfWork`. La aplicación no conoce SQLite, PostgreSQL, HTTP, Meilisearch ni Gemini.
4. **Composition Root único.** El cableado concreto se hace solo en `backend/cmd/bravohome/main.go`.
5. **Entidad unificada.** Artículos y ubicaciones viven en la tabla `entities`, distinguidos por `entity_types.is_location`. No crear tablas `items` ni `locations`.
6. **Migraciones duales.** Todo cambio de esquema lleva migración Goose equivalente en `migrations/sqlite3` y `migrations/postgres`.
7. **Multi-tenant obligatorio.** Todo repositorio de datos de colección recibe un `vo.TenantID` y filtra por `group_id`; un `TenantID` cero se rechaza. Los repositorios de identidad están ligados al usuario y las pocas excepciones están listadas en el ADR-010. Nunca exponer entidades de dominio o Ent directamente en HTTP: usar los DTOs de `application/dto`.
   - Los identificadores son `vo.ID` (UUID propio, ADR-009). No importar `google/uuid` fuera de los adaptadores.
   - Los casos de uso reciben un `dto.Actor` y vuelven a comprobar permisos (`RequireOwner`, `RequireUserToken`).
8. **Código generado.** No editar a mano `backend/internal/adapters/outbound/persistence/ent/gen/` ni `frontend/adapters/api/types/data-contracts.ts`. Regenerar con `task generate`. El CLI de Ent es una directiva `tool` de `go.mod` (`go tool ent`): nunca `go run -mod=mod`, que resuelve versiones distintas en cada ejecución.
9. **Sidecar sin dependencias.** `bravohome-ai/` usa solo APIs nativas de Node y aplica la misma guardia SSRF y validación de salida.

## Reglas de Seguridad

- Sesiones con tokens opacos SHA-256 revocables, nunca JWT. Cookies `HttpOnly`, `Secure`, `SameSite`.
- API keys `bh_` con HMAC-SHA256 y pepper de al menos 32 bytes, aceptadas solo en `Authorization: Bearer`.
- Contraseñas Argon2id (`m=65536, t=3, p=2`), longitud 12 a 128, sin reglas de composición (NIST SP 800-63B).
- Toda petición saliente a URLs de terceros pasa por `publicOnlyDialer` (SSRF, incluido DNS64 y metadatos cloud).
- Texto de usuario hacia LLM siempre delimitado. La salida del LLM se parsea como JSON estricto y nunca dispara escrituras sin revisión humana.
- Nunca registrar secretos ni PII. Secretos de configuración se redactan como `[REDACTED]`.
- Prohibido `unsafe`, SQL interpolado, `v-html` sin DOMPurify y `exec` con intérprete de shell.

## Convenciones de Código

- **Entidades y Value Objects:** PascalCase (`Entity`, `AssetID`, `TenantID`).
- **Puertos:** sufijo `Repository`, `Service` o rol explícito (`EntityRepository`, `SearchEngine`, `BlobStore`).
- **Adaptadores:** prefijo con la tecnología (`EntEntityRepository`, `MeilisearchAdapter`, `InMemoryEntityRepository`).
- **Casos de uso:** sufijo `UseCase` (`EntityUseCase`).
- **Go:** `gofumpt`, errores envueltos con `%w`, `context.Context` como primer parámetro.
- **Frontend:** componentes `.vue` en PascalCase con import explícito; composables `use-kebab-case.ts`.
- **Tests:** patrón AAA (Arrange-Act-Assert). Unitarios junto al código (`*_test.go`, `*.spec.ts`); integración, E2E y seguridad en `tests/`.

## Cambios de Esquema

1. Modificar `backend/internal/adapters/outbound/persistence/ent/schema/`.
2. `task db:generate` (regenera `ent/gen` desde cero y comprueba que no hay ficheros corruptos).
3. Obtener el DDL pendiente con `task db:schemadump` para `sqlite3` y para `postgres`, contra bases migradas a la última versión.
4. Crear `NNNNN_nombre.sql` con el mismo número en `migrations/sqlite3/` y `migrations/postgres/`.
5. `task go:test:postgres`: `TestSchemaMatchesMigrations` falla si las migraciones no reproducen el esquema Ent.

Todo repositorio nuevo debe comprobar sus referencias dentro de la colección (`refs.go`) y añadirse a `isolation_test.go`.

## Rutas HTTP y Autenticación

- Las rutas nuevas se montan con las cadenas de `httpapi.Chains`: `User` (userMW), `Owner` (ownerMW), `Asset` (assetMW) y `WS`. Nunca se monta una ruta de datos sin cadena.
- Los controladores leen el actor con `web.ActorFrom`, decodifican con `web.Decode` (JSON estricto + validator/v10) y devuelven errores de dominio; `web.Error` los traduce al formato uniforme.
- Los eventos de seguridad se registran con `out.SecurityAuditLogger`. En `Detail` solo van IDs opacos, IPs y motivos; las claves con nombre sensible se descartan.
- Los clientes HTTP hacia URLs de terceros se crean con `security.NewGuard(...).HTTPClient(...)`.
- Los tests de pila completa van en `backend/internal/integration`; decisiones en el ADR-012.
- Una ruta nueva con parámetros se añade al mapa `fill` de `integration/bola_test.go`, que recorre el router y falla si falta. Si toca casos de uso nuevos, se añade también a un escenario de `integration/faults_test.go`: un fallo de base de datos debe llegar como `500` genérico.
- Las comparaciones de fechas en los repositorios usan `t.UTC()`: SQLite compara las fechas como texto y el scheduler pasa la hora local.
- Toda mutación de datos de colección publica su tema en `out.EventPublisher` (`entity.mutation`, `tag.mutation`...) después de confirmar la transacción: el hub WebSocket y Meilisearch dependen de ello (ADR-013).
- Las subidas multipart usan `formFile`/`cleanupForm` de `v1/attachments.go`; el tamaño lo acota `mid.MaxBodySize`. Las rutas que mueven ficheros grandes amplían sus plazos con `extendDeadlines`, nunca el servidor entero.

## Ficheros, Backups y Trabajos Asíncronos

- Las claves de blob se construyen solo con `transfer.DocumentKey`, `IconKey`, `ExportKey` e `ImportKey` (`<gid>/...`). Nunca a partir de nombres o rutas del cliente.
- El tipo MIME de un fichero subido lo decide `media.ResolveMime` (contenido antes que cabecera). Los adjuntos se sirven con `Content-Security-Policy: sandbox`, e `inline` solo si `media.IsInlineSafe`.
- Quien borre adjuntos o entidades libera los blobs huérfanos con `collectGarbage` o `gcBlobs`, que comprueban `CountByPath` antes de borrar.
- Cambiar el formato del backup (`reporting/wire.go`, las tablas de `transfer.Tables`) exige subir `transfer.SchemaVersion` y mantener los tests de ida y vuelta y anti Zip Slip.
- Los trabajos largos se encolan con `out.JobQueue` y los procesa `in.JobRunner` desde `adapters/inbound/worker`. Deben ser idempotentes: un mensaje repetido no puede duplicar efectos. Las colas nuevas se abren en `pubsub.OpenQueue` al arrancar.
- Los envíos a URLs que configura el usuario (notifiers) pasan por `out.NotificationSender`. El adaptador Shoutrrr inyecta la guardia SSRF y rechaza los servicios que no la admiten.

## Etiquetas e Integraciones Externas

- Las descargas de URLs de terceros (fotos de IA, páginas, imágenes de códigos de barras, Iconify) usan `webfetch.Fetcher` con un cliente de `security.Guard`. No crear `http.Client` propios para esos destinos.
- El renderizador de etiquetas no hace peticiones de red: las imágenes de una plantilla solo entran como data URL. Un tipo de objeto Fabric.js nuevo se añade en `labelmaker/fabric.go` con sus límites y entra en `FuzzParseCanvas`.
- El comando de impresión se ejecuta con `exec.Command` y argumentos tokenizados (`labelmaker.SplitCommand`); nunca a través de una shell. El fichero se pasa con `{{.FileName}}`.
- Todo texto de usuario o de terceros que entre en un prompt pasa por `cleanDelimited`/`cleanInline` (`ai/prompt.go`), y toda salida del modelo pasa por `parseProduct`. La IA solo propone: ningún caso de uso guarda su respuesta.
- Los errores de proveedores externos se devuelven como `out.ErrUpstream` (502 genérico) y "sin coincidencias" como `out.ErrNoMatch` (422). Nunca se reenvía el cuerpo del proveedor. Decisiones en el ADR-015.

## Contrato OpenAPI

- Toda ruta nueva lleva anotaciones swag (`@Summary`, `@Tags`, `@Router`, `@Param`, `@Success`/`@Failure`) y se regenera con `task generate`. `TestOpenAPIMatchesRouter` falla si el router y el contrato no coinciden, y `task generate:check` si `openapi.json` o `data-contracts.ts` están desactualizados.
- Un tipo propio que se serializa como texto (`MarshalText`) se añade a `backend/.swaggo` con la clave corta `paquete.Tipo`. Un tipo propio que admite `null` sin ser puntero lleva `extensions:"x-nullable"`.
- swag es la v2 (`v2.0.0-rc5`); la v1 solo genera Swagger 2.0. Decisiones en el ADR-016.

## Frontend

- Capas: `domain/` y `shared/` son TypeScript puro (sin Vue, Nuxt ni Pinia). `application/` solo usa Vue, Pinia y sus puertos (`application/ports.ts`), nunca `adapters/`. `ui/` nunca usa `fetch`, `WebSocket` ni `localStorage`. Lo comprueban ESLint y `frontend/tests/architecture.spec.ts`.
- No hay auto-imports: se importan explícitamente los componentes `.vue`, `ref`/`computed`, `definePageMeta` (`#imports`) y `NuxtPage` (`#components`).
- Los adaptadores nuevos se registran en el composition root `adapters/plugins/01.composition.ts`; los stores y composables de aplicación los obtienen con `usePorts()`.
- Cada método de las clases cliente (`adapters/api/classes`) usa `route('/v1/...', params)` con la ruta literal del contrato; `tests/api-contract.spec.ts` lo cruza con `docs/api/openapi.json`.
- Un tema nuevo se añade en `domain/themes.ts`, `ui/assets/css/themes.css` y `public/set-theme.js`. `tests/themes.spec.ts` exige que coincidan y que cumpla WCAG AA.
- Los textos van en `locales/*.json` con sintaxis ICU (`{count, plural, ...}`), con las mismas claves en todos los idiomas.
- `frontend/.npmrc` usa `node-linker=hoisted` (carpeta sincronizada). No declarar `vue-router`: se usa el de Nuxt.
- Los diálogos se abren con `openDialog(id, params)` (`ui/composables/use-dialogs.ts`). Un diálogo nuevo se añade a `DialogParams`, `DialogResults` y `DIALOG_IDS`. Los diálogos que usan varias vistas se montan una sola vez en `layouts/default.vue`.
- Las páginas autenticadas llevan `definePageMeta({ middleware: 'auth' })` y recargan sus datos con `useLiveReload([...temas], load)`.
- La lógica que no toca el DOM (URL, árboles, protocolos, cálculos) va en `domain/` con su `*.spec.ts`. El hardware (cámara, Bluetooth, workers) va en `adapters/`.
- Nunca se navega a una URL escaneada de otro origen. Una propuesta de IA solo rellena el formulario.
- Los iconos MDI se importan con `~icons/mdi/*` (`ui/components/Location/icon-map.ts`). Un icono de Iconify fuera del mapa se guarda en el backend como `custom:`.
- `tests/i18n.spec.ts` falla si una clave usada en `ui/` no existe en todos los idiomas.

## SPA Embebida y E2E

- `task ui:build` copia `frontend/.output/public` a `backend/internal/adapters/inbound/http/static/public/` (ignorada en git salvo `.gitkeep`). `task build` genera el binario con la SPA.
- La CSP de la SPA autoriza los scripts en línea y los import maps por hash al arrancar (`static.BuildCSP`). No añadir scripts en línea ni orígenes externos sin actualizar `BuildCSP` y su test. Tras actualizar Nuxt, ejecutar los E2E: un script en línea sin hash deja la SPA en blanco.
- Los E2E (`tests/e2e`) registran solo 2 usuarios en `global-setup.ts`, porque el registro está limitado a 5 por minuto. Cada test crea su propia colección con `freshCollection`. La instancia no puede estar en modo demo. Decisiones en el ADR-017.

## Sidecar, Docker y CI

- `bravohome-ai/` no tiene `package.json`. Toda descarga saliente pasa por `guardedGet` (guardia SSRF con `net.BlockList` y `lookup` propio), y toda salida de Gemini por `parseGemini`/`sanitizeProduct`. Los cambios se prueban con `task ai:test`.
- `inject.js` no usa sumideros de HTML (`innerHTML`, `eval`, estilos en línea); `test/inject.test.js` lo comprueba. Se engancha a la SPA por `#photo-uploader`, `#item-*` y `data-testid`: si cambia `Entity/CreateModal.vue`, hay que ejecutar `tests/e2e/specs/sidecar.spec.ts`. La IA solo selecciona etiquetas existentes; nunca crea nada.
- Detrás del sidecar, BravoHome necesita `BRAVOHOME_OPTIONS_TRUST_PROXY=true` y no se publica en la red sin el proxy delante (ADR-018).
- Las etapas 1-4 de `docker/Dockerfile*` son idénticas (`task docker:check`). Las imágenes base van fijadas como `tag@sha256:...` y las acciones de GitHub por SHA de commit con la versión en comentario (`uses: org/accion@<sha> # vX.Y.Z`); las actualiza Dependabot con 7 días de cooldown. Nada de `curl | sh` en CI.
- Un hallazgo de Semgrep se corrige; solo se suprime con `// nosemgrep: <regla>` y el motivo en la misma línea o la anterior.
- Un driver cloud nuevo se registra en `storage/blob.go` o `pubsub/queue.go`, con su test `//go:build cloud` y su servicio en el job `cloud` de CI. Si la URL de suscripción no se deriva de la del tema, se documenta en `subscriptionURL`.
- Un objetivo de fuzzing nuevo se añade a `task go:fuzz` y a la matriz `fuzz` de `ci.yml`. Una alerta de ZAP se acepta solo en `tests/security/zap/rules.tsv`, con su motivo.

## Flujo de Trabajo

- Trabajar por fases según `../plan.md`; cada fase cierra con su gate de verificación.
- Al cerrar una fase, actualizar `README.md` (tabla de estado), el ADR de cualquier decisión nueva y `docs/user-stories.md`.
- Un requisito **Must** nuevo lleva su fila en `docs/traceability.md` con referencias `ruta::Test`; `archtest/traceability_test.go` lo comprueba. La cobertura de dominio y casos de uso no baja del 85 % (`task go:cover:core`).
- Antes de un commit, el hook `.githooks/pre-commit` ejecuta gitleaks. Activarlo con `task setup`.
