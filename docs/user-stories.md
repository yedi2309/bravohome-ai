# Especificación de Requisitos e Historias de Usuario

Requisitos derivados de los casos de uso UC1–UC18 y de las secciones de API y seguridad de la especificación. La columna **Estado** se actualiza al cerrar cada fase.

Leyenda: ⏳ pendiente · 🟡 implementado en parte (reglas de dominio o API listas; falta alguna pieza de una fase posterior) · ✅ verificado de extremo a extremo.

Actores: **Anónimo**, **Miembro** (rol `user` en la colección), **Propietario** (rol `owner`, hereda todo lo del miembro).

## 1. Clasificación MoSCoW de Requisitos

### 1.1 Requisitos funcionales

| ID | UC | Descripción | Prioridad | Fase | Criterio de verificación | Estado |
|---|---|---|---|---|---|---|
| **RF-01** | UC2 | Registro con email y contraseña (12–128 caracteres, NIST 800-63B), con o sin token de invitación. Crea una colección personal con datos iniciales. | **Must** | 3–4 | Integración `POST /users/register` → `204`; bootstrap con 2 tipos, 8 ubicaciones y 6 etiquetas. | ✅ |
| **RF-02** | UC1 | Login local con tokens opacos revocables y cookies `HttpOnly`. | **Must** | 3 | Integración `POST /users/login` → `200` con cookies; token guardado como SHA-256. | ✅ |
| **RF-03** | UC1 | Login OIDC con PKCE S256, `state`, `nonce` y filtros opcionales `email_verified` y `allowed_groups`. | **Should** | 3 | Integración contra IdP simulado. | ✅ |
| **RF-04** | UC3 | Recuperación y restablecimiento de contraseña con revocación de todas las sesiones. | **Must** | 3, 5 | `forgot-password` responde siempre `204` y audita sus fallos; `reset-password` revoca sesiones; enlace offline de la CLI; envío SMTP real contra un relé de prueba. | ✅ |
| **RF-05** | UC4 | Gestión de API keys `bh_` (mostradas una sola vez), idioma, tema y preferencias sincronizadas. | **Must** | 3, 7 | Integración de API keys; fusión a tres bandas (`use-view-preferences-sync.spec.ts`); pantallas de `/profile` con API keys, idioma, 31 temas e impresora (Fase 8). | ✅ |
| **RF-06** | UC5 | CRUD de entidades unificadas (artículos y ubicaciones) con campos de compra, venta y garantía. | **Must** | 4 | Unitarios de dominio + integración `/entities`. | ✅ |
| **RF-07** | UC6 | Jerarquía padre/hijo con override de ubicación, sincronización de hijos y prevención de ciclos. | **Must** | 1, 4 | Unitarios de invariantes de ubicación. | ✅ |
| **RF-08** | UC7 | Etiquetas jerárquicas con profundidad máxima 5 y sin ciclos. | **Must** | 1, 4 | Unitarios de dominio de `Tag`. | ✅ |
| **RF-09** | UC8 | Adjuntos (foto, manual, garantía, recibo, otros) con deduplicación BLAKE3 y miniaturas con orientación EXIF. | **Must** | 5 | Integración de subida + worker de miniaturas. | ✅ |
| **RF-10** | UC9 | Búsqueda avanzada (texto sin acentos, `#assetId`, etiquetas, tipos, campos personalizados, ordenación y paginación) con motor SQL o Meilisearch. | **Must** | 4 | Tests de contrato compartidos por ambos adaptadores. | ✅ |
| **RF-11** | UC9 | Búsquedas guardadas y filtros sincronizados en la URL. | **Could** | 8 | `domain/search-query.spec.ts` (14 parámetros ida y vuelta, valores hostiles); búsquedas guardadas en las preferencias (`preferences.spec.ts`); E2E de `/search` en la revisión visual. | ✅ |
| **RF-12** | UC10 | "Get info with AI": propuesta de ficha a partir de texto con Gemini y Google Search. | **Should** | 6 | Integración `POST /products/ai-lookup` (`503` sin clave, sin persistencia, `429`); adaptador contra Gemini simulado. | ✅ |
| **RF-13** | UC10 | "Picture to AI": identificación por foto con Cloud Vision y enriquecimiento con Gemini. | **Should** | 6 | Integración `picture-lookup` (`422` sin coincidencias, MIME por contenido); adaptador contra Vision y Gemini simulados. | ✅ |
| **RF-14** | UC11 | Escáner de QR y códigos de barras, consulta de producto por EAN y modo de realidad aumentada. | **Should** | 6, 8 | `solveHomography`, `ar-tracker` y `scan.spec.ts` (QR de otro origen nunca se navega, GTIN, UPC-E); integración de búsqueda por EAN. Falta la prueba manual con cámara real. | 🟡 |
| **RF-15** | UC12 | Editor visual de plantillas de etiquetas (Fabric.js) con 17 placeholders, autoajuste y deshacer/rehacer. | **Must** | 8 | E2E `label-editor.spec.ts` (texto + QR, Ctrl+S, vista previa del servidor, deshacer); `labels.spec.ts` (17 placeholders, autoajuste binario, 50 pasos). | ✅ |
| **RF-16** | UC13 | Impresión de etiquetas en PDF/PNG, por lotes, por rango de Asset IDs y por comando del sistema. | **Must** | 6 | Integración de render PNG/PDF por entidades, ubicaciones y rango; impresión con proceso auxiliar sin shell. | ✅ |
| **RF-17** | UC13 | Impresión Bluetooth en Supvan T50M Pro. | **Could** | 8 | `labels.spec.ts` › Supvan: tramas XOR, RLE ida y vuelta, raster de 384 puntos y troceado por MTU de 512 bytes. Falta la prueba manual con la impresora. | 🟡 |
| **RF-18** | UC14 | Plantillas de artículos con campos y valores por defecto. | **Should** | 4 | Integración `/templates/{id}/create-item`. | ✅ |
| **RF-19** | UC14 | Mantenimientos programados y completados con notificación diaria a las 08:00. | **Should** | 4, 5 | Unitarios del ciclo de vida; `TestDailyMaintenanceNotifications`: envío a las 08:00 solo a notifiers activos de la colección, fallo parcial y sin sender. | ✅ |
| **RF-20** | UC15 | Gestión de miembros, invitaciones (1–100 usos) y tipos de entidad. | **Must** | 4 | Integración `/groups/*` con `ownerMW`. | ✅ |
| **RF-21** | UC16 | Notifiers (Shoutrrr) con botón de prueba y moneda de la colección. | **Should** | 5 | Integración con guardia SSRF. | ✅ |
| **RF-22** | UC17 | Importación y exportación CSV a prueba de *formula injection*. | **Must** | 5 | Fuzzing del importador + test de neutralización. | ✅ |
| **RF-23** | UC17 | Backup y restauración ZIP de la colección con progreso en tiempo real. | **Must** | 5 | Test de ida y vuelta + test anti Zip Slip. | ✅ |
| **RF-24** | UC18 | Acciones de mantenimiento y borrado total del inventario (solo propietario, bloqueado en demo). | **Must** | 5 | E2E `wipe-inventory.spec.ts`: confirmación escrita, borrado de artículos y etiquetas, y 403 para un miembro; test de autorización del backend. | ✅ |
| **RF-25** | — | Sincronización en tiempo real entre pestañas y miembros por WebSocket. | **Should** | 4, 7 | Integración del hub filtrando por colección. | 🟡 |
| **RF-26** | — | Estadísticas de la colección (totales, valor, evolución de precio, por ubicación y etiqueta). | **Should** | 4 | Integración `/groups/statistics*`. | ✅ |
| **RF-27** | — | Iconos de ubicación desde Iconify o subidos, sanitizados. | **Could** | 6 | Integración de subida e Iconify con saneado SVG; fuzzing del sanitizador; aislamiento por colección. | ✅ |
| **RF-28** | — | Sidecar `bravohome-ai` que añade IA a una instancia existente. | **Could** | 9 | 43 tests `node:test` (proxy HTTP/WS, inyección, `/__ai/fill`, guardia SSRF, prompt y salida del modelo) y E2E `sidecar.spec.ts` que rellena el modal real a través del proxy. | ✅ |
| **RF-29** | — | Modo demo con datos de ejemplo. | **Should** | 5 | Arranque con `BRAVOHOME_DEMO=true`. | ✅ |
| **RF-30** | — | Aplicación instalable (PWA) con interfaz en varios idiomas. | **Should** | 7 | Auditoría Lighthouse PWA; tests de i18n. Fase 7: manifiesto, service worker y `es`/`en` con ICU (`adapters.spec.ts`); faltan Lighthouse y los 42 locales restantes. | 🟡 |
| **RF-31** | UC10, UC11 | Cada usuario introduce sus propias API keys de IA (Gemini, Anthropic, OpenAI y Cloud Vision) y elige el proveedor; se guardan cifradas y nunca se devuelven ([ADR-021](adr/021-claves-ia-por-usuario.md)). | **Should** | 10 | Integración `ai_settings_test.go` (cifrado en la BD, sin claves en la respuesta, aislamiento entre usuarios, validación); adaptadores contra Anthropic, OpenAI y Gemini simulados; `secretbox_test.go`; `domain/ai-settings.spec.ts`. | ✅ |

### 1.2 Requisitos no funcionales

| ID | Tipo | Descripción | Prioridad | Criterio de verificación | Estado |
|---|---|---|---|---|---|
| **RNF-01** | Arquitectura | `internal/domain` solo importa la librería estándar; ningún handler accede a Ent ni a SQL. | **Must** | Test de arquitectura en CI. | ✅ |
| **RNF-02** | Seguridad (API1 BOLA) | Ningún usuario accede a datos de una colección a la que no pertenece. | **Must** | Barrido de las 45 operaciones con parámetros del router (`bola_test.go`, sin oráculo de existencia) más tests cross-tenant de repositorios, handlers y WebSocket. | ✅ |
| **RNF-03** | Seguridad (ASVS V2) | Contraseñas Argon2id, comparación en tiempo constante e igualación temporal ante usuarios inexistentes. | **Must** | Unitarios del hasher y test de enumeración. | ✅ |
| **RNF-04** | Seguridad (T1110) | Límite de intentos en login y recuperación: 5 por minuto con backoff de 10 s a 5 min. | **Must** | Test que espera `429` con `Retry-After`. | ✅ |
| **RNF-05** | Seguridad (API7 SSRF) | Bloqueo de loopback, redes privadas, bogons, metadatos cloud y prefijos DNS64 en toda petición saliente a URLs de terceros. | **Must** | Tests negativos en notifiers, IA y sidecar (`bravohome-ai/test/ssrf.test.js`: DNS64, metadatos, IPv4 mapeada, resolución y redirecciones). | ✅ |
| **RNF-06** | Seguridad (A03) | Sanitización SVG, neutralización CSV, anti Zip Slip y Zip Bomb, comandos sin shell. | **Must** | Fuzzing y tests negativos. | ✅ |
| **RNF-07** | Seguridad (LLM Top 10) | Prompts delimitados, salida JSON estricta, revisión humana obligatoria y límites de consumo. | **Must** | Fuzzing del parser JSON de IA, test de delimitadores del prompt y del `aiLimiter` por usuario. | ✅ |
| **RNF-08** | Seguridad (config) | El servidor no arranca si el pepper de API keys tiene menos de 32 bytes; los secretos se redactan. | **Must** | Test de arranque y de serialización. | ✅ |
| **RNF-09** | Auditoría (NIST CSF Detect) | Eventos de seguridad estructurados sin secretos ni PII. | **Must** | Tests de emisión de cada evento, incluidos `import.started` y los fallos silenciosos de `forgot-password`, sin email en el detalle. | ✅ |
| **RNF-10** | Portabilidad | Binario estático `CGO_ENABLED=0` para amd64, arm64 y arm, con SPA embebida. | **Must** | SPA embebida con `//go:embed` y CSP por hash (`static_test.go`); build `-tags nodynamic` para linux/amd64, arm64 y arm verificado en local; job `multiarch` de CI con buildx. | ✅ |
| **RNF-11** | Persistencia | Funcionalidad idéntica con SQLite3 y PostgreSQL. | **Must** | Suite de integración contra ambos motores. | ✅ |
| **RNF-12** | Rendimiento | API con respuesta inferior a 200 ms en el percentil 95 para listados de hasta 10.000 entidades. | **Should** | Prueba de carga y métricas OpenTelemetry. | ⏳ |
| **RNF-13** | Calidad | Cobertura superior al 85 % en dominio y casos de uso. | **Must** | `task go:cover:core`: 87,7 % en dominio (99,0 %) y casos de uso (83,4 %) con toda la suite; inyección de fallos SQL en cada operación de dos escenarios. | ✅ |
| **RNF-14** | Supply chain | 0 vulnerabilidades HIGH/CRITICAL en imagen y dependencias; SBOM y firma. | **Must** | Primera ejecución verde del CI (PR #13): Trivy de las 4 imágenes sin HIGH/CRITICAL, govulncheck, `pnpm audit`, Semgrep, Syft (CycloneDX + SPDX); Cosign en `main`. Imágenes base por digest y acciones por SHA. | ✅ |
| **RNF-15** | Despliegue | Contenedor sin root, sistema de ficheros de solo lectura y sin capacidades. | **Must** | `docker-compose.yml` endurecido; smoke test de CI y local: hardened healthy, usuario 65532, rootfs de solo lectura, sin shell; sidecar sin npm, usuario 1000. | ✅ |
| **RNF-16** | Usabilidad | Diseño Liquid Glass responsivo, temas claro y oscuro sin FOUC, `prefers-reduced-motion`. | **Should** | E2E `visual.spec.ts` (7 vistas en Light y Dark Glass, escritorio y Pixel 7) y `liquid-glass.spec.ts` (blur, squircles, dock en píldora, contraste, curva de resorte y sin FOUC, medidos con estilos computados). | ✅ |
| **RNF-17** | Accesibilidad | Contraste WCAG 2.2 AA y navegación completa por teclado. | **Should** | Contraste AA de los 31 temas (`tests/themes.spec.ts`); roles ARIA, foco visible y atajos de teclado en la Command Palette, los diálogos y el árbol. Falta la auditoría axe (Fase 10). | 🟡 |

---

La trazabilidad de cada requisito **Must** a sus tests está en [traceability.md](traceability.md), validada por `archtest/traceability_test.go`.

## 2. Historias de Usuario (Gherkin)

### HU-01: Registro y creación de cuenta (RF-01)

**Como** persona nueva, **quiero** registrarme con mi email y una contraseña, **para** empezar a catalogar mi inventario.

```gherkin
Escenario: Registro exitoso sin invitación
  Dado que el registro está habilitado
  Y que no existe ninguna cuenta con el email "ana@example.com"
  Cuando envío el registro con ese email y una contraseña de 14 caracteres
  Entonces el sistema responde 204 No Content
  Y se crea una colección personal en la que soy propietaria
  Y la colección contiene los tipos "Item" y "Location", 8 ubicaciones y 6 etiquetas por defecto

Escenario: Contraseña demasiado corta
  Cuando envío el registro con una contraseña de 8 caracteres
  Entonces el sistema responde 400 con el error en el campo "password"

Escenario: Email ya registrado
  Dado que ya existe una cuenta con el email "ana@example.com"
  Cuando envío el registro con ese email
  Entonces el sistema rechaza la solicitud sin revelar datos de la cuenta existente

Escenario: Registro con invitación
  Dado un token de invitación válido de la colección "Casa"
  Cuando envío el registro con ese token
  Entonces el sistema responde 204
  Y soy miembro con rol "user" de la colección "Casa"
  Y los usos restantes de la invitación disminuyen en uno
```

### HU-02: Inicio de sesión (RF-02, RNF-03, RNF-04)

**Como** persona registrada, **quiero** iniciar sesión, **para** acceder a mis colecciones de forma segura.

```gherkin
Escenario: Login correcto
  Dado que existe la cuenta "ana@example.com"
  Cuando inicio sesión con la contraseña correcta y "mantener sesión" activado
  Entonces el sistema responde 200 con un token de sesión y un token de adjuntos
  Y establece la cookie "bh.auth.token" con HttpOnly y SameSite=Lax
  Y la sesión caduca en 28 días

Escenario: Credenciales incorrectas sin enumeración
  Cuando inicio sesión con un email inexistente
  Entonces el sistema responde 401 con el mismo mensaje que para una contraseña incorrecta
  Y el tiempo de respuesta es equivalente al de una cuenta existente

Escenario: Fuerza bruta
  Dado que he fallado el login 5 veces en el último minuto desde la misma IP
  Cuando lo intento de nuevo
  Entonces el sistema responde 429 con la cabecera "Retry-After"
  Y se registra el evento de auditoría "auth.login.failure"
```

### HU-03: Aislamiento entre colecciones (RNF-02)

**Como** miembro de una colección, **quiero** que nadie ajeno pueda ver ni modificar mis datos, **para** proteger mi información.

```gherkin
Escenario: Acceso a una entidad de otra colección
  Dado que soy miembro solo de la colección "Casa"
  Y que existe la entidad E1 en la colección "Oficina"
  Cuando pido GET /api/v1/entities/E1 con la cabecera X-Tenant de "Casa"
  Entonces el sistema responde 404

Escenario: Suplantación de colección
  Cuando envío una petición con la cabecera X-Tenant de "Oficina"
  Entonces el sistema responde 403
  Y se registra el evento de auditoría "tenant.access.denied"
```

### HU-04: Crear un artículo dentro de una ubicación (RF-06, RF-07)

**Como** miembro, **quiero** registrar un artículo y situarlo en una ubicación, **para** saber dónde está.

```gherkin
Escenario: Crear artículo en una ubicación
  Dado que existe la ubicación "Garage"
  Cuando creo el artículo "Taladro" con padre "Garage" y precio de compra 89.90
  Entonces el artículo se guarda con un Asset ID nuevo con formato "000-001"
  Y su ubicación efectiva es "Garage"
  Y las demás pestañas abiertas reciben el evento "entity.mutation"

Escenario: Override de ubicación dentro de otro artículo
  Dado que el artículo "Caja de herramientas" está en "Garage"
  Cuando creo "Destornillador" con padre "Caja de herramientas" y ubicación "Office"
  Entonces su ubicación efectiva es "Office"

Escenario: Override no permitido con padre ubicación
  Cuando creo un artículo con padre "Garage" y ubicación "Office"
  Entonces el sistema responde 400 indicando que la ubicación se deriva del padre

Escenario: Ciclo en la jerarquía
  Dado que "A" es padre de "B"
  Cuando intento que "B" sea padre de "A"
  Entonces el sistema responde 400 por ciclo
```

### HU-05: Etiquetas jerárquicas (RF-08)

```gherkin
Escenario: Profundidad máxima
  Dada una cadena de etiquetas de 5 niveles
  Cuando creo una etiqueta hija de la del nivel 5
  Entonces el sistema responde 400 por superar la profundidad máxima
```

### HU-06: Catalogar con IA (RF-12, RNF-07)

**Como** miembro, **quiero** describir un producto y que la IA rellene la ficha, **para** ahorrar tiempo.

```gherkin
Escenario: Propuesta correcta con revisión
  Dado que la IA está configurada
  Cuando escribo "taladro bosch gsb 18v" y pulso "Get info with AI"
  Entonces el formulario se rellena con nombre, descripción, fabricante, modelo, precio, tienda, etiquetas y foto
  Y no se guarda nada hasta que pulso "Crear"

Escenario: IA no configurada
  Dado que BRAVOHOME_AI_GEMINI_API_KEY está vacía
  Y que no he guardado ninguna API key en mi perfil
  Cuando llamo a POST /api/v1/products/ai-lookup
  Entonces el sistema responde 503

Escenario: Uso mi propia clave de IA (RF-31)
  Dado que en Perfil → Inteligencia artificial guardo mi API key de Anthropic y elijo Anthropic
  Cuando pido una ficha con IA
  Entonces la propuesta la genera Claude con mi clave
  Y la API solo me muestra los últimos 4 caracteres de la clave
  Y otro usuario de la instancia no puede ver ni usar mi clave

Escenario: Imagen sugerida apunta a una red interna
  Dado que la respuesta del modelo incluye la imagen "http://169.254.169.254/latest"
  Cuando el sistema intenta descargarla
  Entonces la descarga se bloquea
  Y se registra el evento de auditoría "ssrf.blocked"
  Y se prueba la siguiente imagen candidata
```

### HU-07: Diseñar e imprimir etiquetas (RF-15, RF-16)

```gherkin
Escenario: Imprimir por rango de Asset IDs
  Dada una plantilla de etiqueta con un QR de "{{asset_url}}" y el texto "{{name}}"
  Cuando genero el PDF A4 para los Asset IDs del 1 al 30
  Entonces obtengo un PDF con 30 etiquetas maquetadas según la hoja de la plantilla

Escenario: Límite de render
  Cuando pido renderizar 501 entidades
  Entonces el sistema responde 400
```

### HU-08: Backup y restauración (RF-23, RNF-06)

```gherkin
Escenario: Backup y restauración completos
  Dada una colección con entidades, etiquetas, adjuntos y mantenimientos
  Cuando creo un backup
  Entonces el trabajo pasa por "pending", "running" y "completed"
  Y puedo descargar un ZIP con "manifest.json" de schemaVersion 1
  Cuando lo importo en una colección vacía
  Entonces se restauran todas las tablas con UUIDs nuevos y relaciones intactas

Escenario: ZIP malicioso
  Dado un ZIP con una ruta "../../etc/passwd"
  Cuando lo importo
  Entonces el trabajo termina en "failed"
  Y no se escribe ningún fichero fuera del directorio de la colección
```

### HU-09: Borrar todo el inventario (RF-24)

```gherkin
Escenario: Miembro sin permisos
  Dado que tengo rol "user"
  Cuando llamo a POST /api/v1/actions/wipe-inventory
  Entonces el sistema responde 403

Escenario: Propietario con confirmación
  Dado que soy propietaria y el modo demo está desactivado
  Cuando confirmo el borrado con "wipeTags" activado
  Entonces se eliminan entidades y etiquetas de la colección
  Y se registra el evento de auditoría "inventory.wiped" con severidad alta
```

### HU-10: Exportar CSV seguro (RF-22)

```gherkin
Escenario: Neutralizar fórmulas
  Dado un artículo con nombre "=HYPERLINK(\"http://evil\")"
  Cuando exporto la colección a CSV
  Entonces la celda empieza con una comilla simple y no se interpreta como fórmula
```
