# Modelo de Amenazas — BravoHome

- **Versión:** 1.1 (Fase 3: autenticación, middleware y guardia SSRF implementados; decisiones en el ADR-012)
- **Fecha:** 2026-12-07
- **Metodología:** STRIDE por elemento del diagrama de flujo de datos, con mapeo a MITRE ATT&CK Enterprise y controles OWASP ASVS L2, API Top 10:2023 y LLM Top 10:2025.
- **Regla de mantenimiento:** todo endpoint o integración externa nueva (IA, BLE, OIDC, webhooks) actualiza este documento **antes** de programarse.

## 1. Activos

| ID | Activo | Clasificación | Ubicación |
|---|---|---|---|
| A1 | Credenciales: hashes Argon2id, tokens de sesión, API keys | Secreto | Base de datos (`users`, `auth_tokens`, `api_keys`) |
| A2 | Pepper de API keys, secreto OIDC, claves de IA, SMTP, Meilisearch | Secreto | Variables de entorno o ficheros `_FILE` |
| A3 | Inventario: entidades, precios, números de serie, ubicaciones | Confidencial (puede revelar bienes de valor en un domicilio) | Base de datos |
| A4 | Adjuntos: fotos, facturas, garantías | Confidencial, puede contener PII | Blob storage |
| A5 | Datos personales: nombre, email | PII | Base de datos |
| A6 | Backups ZIP de colecciones | Confidencial | Blob storage (`exports`) |
| A7 | Integridad del binario e imágenes | Crítico | Registro de contenedores |
| A8 | Registros de auditoría | Integridad | Logs y OpenTelemetry |

## 2. Fronteras de confianza

```mermaid
flowchart LR
  subgraph Internet["Zona no confiable"]
    U["Navegador / PWA"]
    ATK["Atacante"]
    EXT["Webs de terceros (imágenes, og:image)"]
  end
  subgraph Edge["Frontera 1: reverse proxy TLS (opcional)"]
    RP["Proxy TLS 1.3"]
  end
  subgraph App["Frontera 2: proceso BravoHome"]
    API["API Go :7745"]
    SC["Sidecar bravohome-ai :7746"]
  end
  subgraph Data["Frontera 3: datos"]
    DB[("SQLite / PostgreSQL")]
    BLOB[("Blob storage")]
    MS[("Meilisearch")]
  end
  subgraph SaaS["Frontera 4: servicios externos"]
    GEM["Gemini / Vision"]
    IDP["Proveedor OIDC"]
    NOTIF["Webhooks / SMTP"]
  end
  U --> RP --> API
  U --> SC --> API
  ATK -.-> RP
  API --> DB
  API --> BLOB
  API --> MS
  API --> GEM
  SC --> GEM
  API --> IDP
  API --> NOTIF
  API -- "publicOnlyDialer" --> EXT
  SC -- "publicOnlyDialer" --> EXT
```

## 3. Análisis STRIDE

| ID | Elemento | STRIDE | Amenaza | Mitigación | MITRE | Verificación |
|---|---|---|---|---|---|---|
| T-01 | Login, registro y reset | **S** Suplantación | Fuerza bruta y relleno de credenciales | `authLimiter` 5 intentos/min con backoff 10 s–5 min, Argon2id, sin enumeración | T1110 | RNF-03, RNF-04 |
| T-02 | Sesión | **S** | Robo de cookie por XSS | Cookies `HttpOnly`/`Secure`/`SameSite`, CSP estricta, DOMPurify, sin `v-html` libre | T1539 | Test de cabeceras y E2E |
| T-03 | API keys | **S** | Fuga de la key en URLs, logs o `Referer` | Solo en `Authorization: Bearer`; rechazadas en cookie y query | T1550.001 | Test negativo |
| T-04 | Token de adjuntos en query | **S** | Reutilización de `?access_token` filtrado | Rol `attachments` sin permisos de escritura ni lectura de API | T1550.001 | Test de roles |
| T-05 | OIDC | **S** | CSRF de login, reproducción de código | PKCE S256, `state`, `nonce` en cookies `HttpOnly`, verificación de firma | T1078 | Integración con IdP simulado |
| T-06 | Recursos por colección | **T** Manipulación / **I** Divulgación | BOLA: acceso a otra colección cambiando IDs o `X-Tenant` | `tenantID` obligatorio en cada puerto, `mwTenant`, `404` en recursos ajenos | T1190 | RNF-02 |
| T-07 | DTOs de entrada | **T** | Asignación masiva (`is_superuser`, `group_id`) | DTOs explícitos, `DisallowUnknownFields`, validator v10 | T1190 | Tests de handlers |
| T-08 | Importación ZIP | **T** | Zip Slip y Zip Bomb | Lista blanca anclada de nombres de entrada (sin `..`, rutas absolutas ni barras invertidas), rechazo de symlinks y duplicados, límites de tamaño, de entradas y de ratio 200:1, rutas de blob validadas en el remapeo y en el adaptador, BLAKE3 verificado (ADR-014) | T1190 | `FuzzBackupOpen`, `FuzzRemap`, `TestBackupRejectsMaliciousArchives`, HU-08 |
| T-09 | Importación y exportación CSV | **T** | Inyección de fórmulas | Prefijo `'` en celdas que empiezan por `= + - @ \t \r` | T1190 | `TestCSVRoundTrip`, `FuzzCSVRead`, HU-10 |
| T-10 | Subida de SVG e iconos | **T** | XSS almacenado vía SVG | Sanitizador SVG, CSP `sandbox`, `Content-Disposition` seguro | T1190 | Fuzzing del sanitizador |
| T-11 | Comando de impresión | **E** Elevación | Inyección de comandos en `PRINT_COMMAND` | `exec.Command(bin, args...)` sin shell, argumentos tokenizados, timeout 60 s | T1059 | Test con metacaracteres |
| T-12 | Notifiers, imágenes de IA, Meilisearch | **I** / **E** | SSRF hacia redes internas o metadatos cloud | `publicOnlyDialer` y RedirectGuard, DNS64/NAT64, TLS obligatorio a Meilisearch; Shoutrrr recibe el cliente y el dialer guardados y rechaza los servicios sin inyección | T1190 | RNF-05, `TestNotifiersAndSSRF` |
| T-13 | IA (Gemini, Vision, sidecar) | **T** | Inyección de prompt que altera datos | Texto delimitado, JSON estricto, revisión humana obligatoria | — (LLM01) | RNF-07 |
| T-14 | IA | **I** | Fuga de datos de otras colecciones o secretos al proveedor | Solo descripción y etiquetas de la colección activa | — (LLM02) | Revisión de código + test |
| T-15 | IA y endpoints costosos | **D** Denegación | Consumo ilimitado y coste | Rate limit por usuario, prompt ≤ 2.000 caracteres, timeouts | — (LLM10) | Test del limitador |
| T-16 | Subidas y render | **D** | Ficheros enormes, imágenes de 100 megapíxeles | `MaxBodySizeByPath`, límite de 10.000 px por lado y 64 Mpx comprobado antes de decodificar, 500 ítems por render | T1499 | `TestThumbnailRejectsHugeDimensionsWithoutDecoding`, `413` en subidas |
| T-17 | Base de datos, logs, entorno | **I** | Exposición de secretos | Hash de tokens, HMAC con pepper, `_FILE`, redacción `[REDACTED]`, gitleaks | T1552 | RNF-08 |
| T-18 | Wipe inventory, borrar colección | **T** / **D** | Destrucción de datos por miembro malicioso o sesión robada | `ownerMW` + comprobación en caso de uso, confirmación, bloqueo en demo, backups | T1485 | HU-09 |
| T-19 | Auditoría | **R** Repudio | Acciones críticas sin rastro | `SecurityAuditLogger` con actor, colección y resultado, sin PII | — | RNF-09 |
| T-20 | Cadena de suministro | **T** | Dependencia o imagen base comprometida | `go.sum`, `--frozen-lockfile`, imágenes por digest, govulncheck, Trivy, SBOM, Cosign | T1195.002 | RNF-14 |
| T-21 | Contenedor | **E** | Ejecución de shell tras un compromiso | Distroless sin shell, usuario 65532, rootfs de solo lectura, `cap_drop: ALL` | T1059 | RNF-15 |
| T-22 | Sidecar proxy | **T** / **I** | Abuso del proxy para alcanzar otros hosts | Destino fijo `BRAVOHOME_URL`, sin proxy abierto, gate de sesión en `/__ai/fill`, `X-Forwarded-*` del cliente descartados | T1090 | `bravohome-ai/test/server.test.js` |
| T-25 | Sidecar `/__ai/fill` | **S** / **D** | Una web ajena dispara búsquedas de IA con la sesión del usuario (CSRF) o agota la cuota | Mismo origen, `Content-Type: application/json`, sesión comprobada en BravoHome, 10 peticiones/min por IP, cuerpo ≤ 100 KB, timeouts | — (LLM10) | `server.test.js`, `sidecar.spec.ts` |
| T-26 | BravoHome tras el sidecar | **S** | Falsificar `X-Forwarded-For` para saltarse límites por IP cuando `TRUST_PROXY=true` | El compose publica `:7745` solo en `127.0.0.1`; el sidecar sustituye las cabeceras `X-Forwarded-*` | T1090 | ADR-018 |
| T-23 | WebSocket | **I** | Recibir eventos de otra colección | Difusión filtrada por GID de la sesión | T1190 | Test del hub |
| T-24 | Adjuntos servidos | **T** | XSS almacenado con un HTML o SVG que dice ser una imagen | Tipo MIME por contenido (`media.ResolveMime`), `inline` solo para imágenes raster y PDF, CSP `sandbox` en toda descarga | T1190 | `TestAttachmentsUploadThumbnailAndSafeServing` |

## 4. Riesgos residuales aceptados

- **Proveedor de IA.** Las descripciones enviadas a Gemini salen de la infraestructura propia. Se informa en la interfaz y la función es opcional.
- **Despliegue sin TLS.** El binario no termina TLS; en producción debe ir detrás de un proxy TLS. La cookie `Secure` solo se activa con HTTPS.
- **Instancias en modo demo.** Son públicas por diseño; las acciones destructivas están bloqueadas.
- **Token de adjuntos tras un logout simple.** Sigue siendo válido hasta caducar o hasta `logout/all`; solo permite descargar adjuntos ([ADR-012](adr/012-autenticacion-y-middleware.md), decisión 4).
- **Registro con email existente.** Responde `409` sin datos de la cuenta; revela que el email está registrado. Mitigado con `registerLimiter` (ADR-012, decisión 1).
- **Confianza en el proxy.** Con `BRAVOHOME_OPTIONS_TRUST_PROXY=true` el backend acepta `X-Forwarded-*` de cualquier cliente; exponerlo sin el proxy delante permitiría falsificar la IP (ADR-018).
- **Limitadores en memoria.** Se reinician al reiniciar el proceso y no se comparten entre réplicas; BravoHome se despliega como binario único (ADR-012).

---

## 5. Controles de la especificación: Seguridad Avanzada, Cumplimiento y DevSecOps (OWASP, NIST, MITRE ATT&CK, SDL y OWASP SAMM)

Toda la implementación de **BravoHome** y `bravohome-ai` debe cumplir de forma verificable los siguientes marcos de ingeniería de seguridad:

### 5.1 Controles OWASP (Top 10, ASVS Nivel 2, API Security Top 10:2023 y LLM Top 10:2025)
| Marco / Categoría | Requisito Concreto en BravoHome |
|---|---|
| **API1:2023 BOLA / ASVS V4** | Todo repositorio exige `tenantID (GID)` como parámetro obligatorio en la firma del puerto; prohibidas consultas sin predicado `group_id = GID`. Validar pertenencia en `mwTenant` y rol `owner` en `mwGroupOwner` + caso de uso (defensa en profundidad). |
| **API2:2023 Broken Auth / ASVS V2–V3** | Tokens opacos SHA-256 revocables en BD; cookies `HttpOnly`, `Secure` (en HTTPS), `SameSite=Lax`; API Keys `bh_` con HMAC-SHA256 + pepper `>= 32B` solo vía `Authorization: Bearer`; OIDC con PKCE `S256`, `state`, `nonce` y verificación opcional de `email_verified` y `allowed_groups`. |
| **API3:2023 BOPLA / ASVS V5** | Prohibido enlazar entidades de dominio o Ent directamente al cuerpo HTTP. Cada endpoint usa DTOs inmutables (`Create`/`Update`/`Patch`) validados con `validator/v10` y `DisallowUnknownFields` en decodificación JSON estricta. |
| **API4:2023 Resource Consumption** | `MaxBodySizeByPath` (11 MB general / 1025 MB import ZIP), límites estrictos en imágenes (8 MB / 10,000 px), render (500 ítems / 1000 assets), prompt IA (`2000` chars), `settings` (`64 KiB`), timeouts de lectura/escritura y rate limiters dedicados (incl. rate limit por usuario en `/v1/products/ai-*`). |
| **API7:2023 SSRF / A10** | `publicOnlyDialer` (resolución DNS previa + bloqueo de loopback, RFC1918, link-local, bogon, metadatos cloud `169.254.169.254`/`fd00:ec2::254` y prefijos DNS64/NAT64 `64:ff9b::/96`) aplicado en Notifiers, descarga de fotos IA y `bravohome-ai`; TLS obligatorio en Meilisearch fuera de red local. |
| **A03 Injection / ASVS V5 & V12** | Ent ORM parametrizado; sanitización estricta de SVG (eliminación de `<script>`, event handlers `on*`, `foreignObject`, URIs `javascript:`/`data:` externas); `DOMPurify` en render Markdown; neutralización de *CSV Formula Injection*; validación **anti-Zip Slip** (`filepath.Clean` + rechazo de `..` y symlinks + límite de ratio de descompresión contra *Zip Bombs*); ejecución de `PRINT_COMMAND` mediante `exec.Command(bin, args...)` sin intérprete shell. |
| **A05 Misconfiguration / ASVS V14** | Cabeceras COEP/COOP/CORP, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, CSP estricta en SPA y `sandbox` CSP en adjuntos/iconos; desactivación de `debug` fuera de `127.0.0.1`; redacción `[REDACTED]` en logs y configuración. |
| **OWASP LLM01/02/05/10 (2025)** | **Prompt Injection**: aislar el texto del usuario con delimitadores y prohibir que la respuesta del LLM dispare acciones de escritura automáticas (siempre revisión humana en el modal). **Output Handling**: parseo JSON estricto, truncado de campos, validación numérica de precio y saneamiento de URLs con `publicOnlyDialer`. **Data Privacy**: nunca incluir secretos, tokens ni datos de otros tenants en prompts enviados a Gemini/Vision. **Unbounded Consumption**: rate limiting por usuario/IP y timeouts acotados en `ai-lookup`, `picture-lookup` y `bravohome-ai`. |

### 5.2 Alineación con Marcos NIST
- **NIST SP 800-63B (Identidad Digital — AAL2)**:
  - Contraseñas de **mínimo 12 caracteres** (soportando passphrases hasta 128 caracteres y espacios Unicode), sin reglas obsoletas de composición obligatoria ni rotación periódica forzada; validación opcional contra listas de contraseñas comprometidas; hashing **Argon2id** (`m=65536 KiB, t=3, p=2`); bloqueo por tasa exponencial; revocación global de sesiones (`logout/all`) tras cambio o restablecimiento de contraseña.
- **NIST CSF 2.0 (Govern, Identify, Protect, Detect, Respond, Recover)**:
  - *Govern & Identify*: inventario de activos y dependencias mediante **SBOM** (CycloneDX/SPDX) y clasificación de datos (PII, credenciales, adjuntos).
  - *Protect*: Clean Architecture, mínimo privilegio (`owner` vs `user`, contenedor non-root `65532`), cifrado en tránsito (TLS 1.3 en reverse proxy / `ssl_mode=require` en PostgreSQL) y protección de secretos (`_FILE`).
  - *Detect*: `SecurityAuditLogger` estructurado en JSON/OTel registrando (sin secretos ni PII sensible) eventos críticos: `auth.login.success|failure`, `auth.oidc.callback`, `auth.password.reset`, `apikey.create|revoke`, `tenant.access.denied`, `group.member.removed`, `inventory.wiped`, `export.created|downloaded`, `import.started|failed`, `ssrf.blocked`.
  - *Respond & Recover*: revocación inmediata de sesiones/API keys, backups ZIP verificables con integridad de esquema (`manifest.json`), SQLite WAL y procedimientos documentados de rotación de `BRAVOHOME_AUTH_API_KEY_PEPPER` y respuesta a CVEs.
- **NIST SSDF (SP 800-218) & SP 800-53 Rev. 5**:
  - Controles implementados: `AC-3`/`AC-6` (control de acceso y mínimo privilegio), `AU-2`/`AU-9` (auditoría inmutable), `IA-5` (gestión de autenticadores), `SC-8`/`SC-13` (criptografía aprobada), `SI-10` (validación de entradas), `PW`/`PS`/`RV` del SSDF automatizados en CI.

### 5.3 Modelado de Amenazas basado en MITRE ATT&CK (Enterprise)
| Técnica MITRE ATT&CK | Escenario de Ataque en BravoHome | Mitigación Arquitectónica Obligatoria | Detección / Telemetría |
|---|---|---|---|
| **T1110** Brute Force / Credential Stuffing | Ataques automatizados contra `/v1/users/login`, `/reset-password` o `/register` | `authLimiter` con backoff exponencial (10s→5m), `registerLimiter`, Argon2id costoso en memoria, timing equalization | Alerta OTel/Audit en picos de `auth.login.failure` y HTTP `429` |
| **T1552** Unsecured Credentials | Filtración de BD SQLite/Postgres, logs o variables de entorno con API keys/secretos | API keys con HMAC-SHA256 + pepper externo (`>=32B`), secretos montados por `BRAVOHOME_*_FILE`, `MarshalJSON` `[REDACTED]`, `gitleaks` en CI | Escaneo continuo de secretos en repositorios y revisión de logs |
| **T1539 / T1550.001** Steal Session Cookie / Alternate Auth | Robo XSS de sesión o abuso de `access_token` en URLs/Referer | Cookies `HttpOnly`/`Secure`/`SameSite`, CSP estricta + `DOMPurify`, `?access_token` limitado exclusivamente al rol `attachments`, API keys prohibidas en query/cookies | Registro de `user_agent`/IP anómalo y revocación vía `/logout/all` |
| **T1190** Exploit Public-Facing App (SSRF, XSS, Zip Slip, CSV/Cmd Inj.) | Subida de SVG/ZIP maliciosos, webhooks a `169.254.169.254`, fórmulas maliciosas CSV o inyección en `PRINT_COMMAND` | Sanitización SVG + CSP sandbox, validación anti-Zip Slip y límites de descompresión, `publicOnlyDialer` + DNS64, neutralización CSV, `exec.Command` sin shell | Eventos `ssrf.blocked`, fallos de importación y alertas DAST/WAF |
| **T1059** Command & Scripting Interpreter | Ejecución de shell tras compromiso de contenedor | Imagen `Dockerfile.hardened` basada en `gcr.io/distroless/static:nonroot` (sin `/bin/sh` ni `wget`), usuario `65532`, `readOnlyRootFilesystem: true`, `cap_drop: [ALL]` | Verificación de políticas de runtime (Falco/Seccomp/AppArmor) |
| **T1195.002** Supply Chain Compromise | Dependencia comprometida en Go, npm/pnpm o imagen base Docker | `go.sum` verificado, `pnpm install --frozen-lockfile`, imágenes base pinneadas por SHA256 digest, `govulncheck`, `trivy`, SBOM + firma `cosign` | Fallo de CI en CVEs `HIGH/CRITICAL` o fallo de verificación de firma |
| **T1485** Data Destruction | Borrado malicioso masivo vía `wipe-inventory` o `DELETE /v1/groups` | Doble control `ownerMW` + verificación en caso de uso, bloqueo en modo demo, confirmación explícita en UI, backups ZIP automáticos/manuales | Alerta de alta severidad en evento `inventory.wiped` y `group.deleted` |

### 5.4 Microsoft SDL y OWASP SAMM v2
- **Microsoft SDL (Ciclo de Vida de Desarrollo Seguro)**:
  1. *Requisitos y Modelado de Amenazas (STRIDE)*: cada nuevo endpoint o integración externa (IA, BLE, OIDC, Webhooks) requiere actualizar la matriz MITRE ATT&CK / STRIDE antes de codificar.
  2. *Diseño Seguro*: Clean Architecture impide fugas de infraestructura hacia reglas de autorización y dominio.
  3. *Implementación Segura*: uso exclusivo de librerías aprobadas, cero `unsafe`, cero interpolación SQL, cero `v-html` sin `DOMPurify`.
  4. *Verificación*: SAST, SCA, Fuzzing de parsers, pruebas de autorización multi-tenant (BOLA) y DAST antes de liberar.
  5. *Respuesta*: guía `SECURITY.md`, política de divulgación coordinada y publicación de parches/advisories.
- **OWASP SAMM v2 (Objetivo Nivel 2–3 en las 5 Funciones)**:
  - *Governance*: políticas como código (`golangci-lint`, reglas arquitectura, revisión obligatoria de PRs con checklist AppSec).
  - *Design*: requisitos de seguridad derivados de ASVS L2, modelado de amenazas MITRE/STRIDE y arquitectura Hexagonal/Clean.
  - *Implementation*: build reproducible, gestión segura de secretos (`_FILE`), eliminación de dependencias obsoletas y endurecimiento de imágenes.
  - *Verification*: pruebas unitarias de invariantes de dominio, tests negativos de seguridad (BOLA, SSRF, Zip Slip, CSRF, SVG XSS), SAST/DAST/Fuzzing en CI.
  - *Operations*: logging de auditoría estructurado, telemetría OTel, rotación de credenciales, backups verificados y gestión de incidentes.

### 5.5 Prácticas DevSecOps y Endurecimiento de Despliegue
- **Gates obligatorios en CI/CD**:
  1. **Secret Scanning**: `gitleaks` en pre-commit y CI.
  2. **Architectural Fitness Tests**: test automatizado en Go que falla si cualquier paquete en `internal/domain/` importa librerías de `adapters/`, `infrastructure/` o terceros.
  3. **SAST**: `golangci-lint` (con `gosec`, `errcheck`, `bodyclose`, `noctx`) + `semgrep` (reglas OWASP Go/TypeScript/Vue).
  4. **SCA y Supply Chain**: `govulncheck ./...`, `pnpm audit --audit-level=high`, generación de SBOM (`syft`), escaneo de imagen (`trivy image --severity HIGH,CRITICAL --exit-code 1`) y firma de artefactos (`cosign`).
  5. **Fuzzing Continuo**: `go test -fuzz` obligatorio sobre importador CSV, descompresor ZIP (`collection_import`), sanitizador SVG, normalizador `bh_fold` y parser JSON de IA.
  6. **DAST**: ejecución de `OWASP ZAP` (baseline + API scan con OpenAPI 3) contra contenedor efímero en CI.
- **Hardening del Contenedor en Producción (`docker-compose.yml` / Kubernetes)**:
  - `user: "65532:65532"`, `read_only: true` (con volumen montado solo en `/data` y `tmpfs` en `/tmp`), `security_opt: ["no-new-privileges:true"]`, `cap_drop: ["ALL"]`, límites de `memory`/`cpus`/`pids_limit`.
