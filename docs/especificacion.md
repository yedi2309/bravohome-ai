<!-- Copia literal de "Prompt inicial.md" (especificación maestra). No editar: los cambios de diseño van a design-doc.md y a los ADR. -->

# Prompt Inicial — Especificación Técnica y UML de **BravoHome**

> **Instrucciones de uso de este prompt:** Copia y entrega este documento íntegro a **Gemini** o **Claude** como especificación maestra para construir **BravoHome** desde cero siguiendo **Clean Architecture**, estándares de seguridad **OWASP** (Top 10, ASVS L2, API Top 10, LLM Top 10) y **NIST** (CSF 2.0, SP 800-63B, SSDF SP 800-218, SP 800-53), modelado de amenazas **MITRE ATT&CK**, ciclo de vida **Microsoft SDL**, madurez **OWASP SAMM v2** y prácticas **DevSecOps**. Contiene el modelo UML 2.5 completo, el esquema de datos exacto (19 entidades), los contratos REST/WebSocket, las reglas de negocio, la especificación del frontend SPA, las integraciones de IA (Google Gemini + Cloud Vision), el protocolo Bluetooth BLE de la impresora Supvan T50M Pro, el microservicio proxy opcional `bravohome-ai`, todas las variables de entorno y la infraestructura Docker endurecida necesarios para construir la aplicación de extremo a extremo.

---

## 0. Rol, Objetivo y Reglas de Ejecución para el LLM

Actúa como un **Equipo Principal de Ingeniería de Software, Ciberseguridad y Diseño UI/UX** (Arquitecto Clean Architecture Backend Go, Arquitecto Frontend Nuxt/Vue, **Ingeniero Senior UI/UX de Apple especializado en el lenguaje de diseño Apple Liquid Glass de iOS 26 / macOS Tahoe**, Ingeniero AppSec/Threat Modeling especialista en OWASP/NIST/MITRE ATT&CK, Ingeniero DevSecOps/SDL y Especialista en UML). Tu objetivo es **diseñar e implementar desde cero la aplicación completa BravoHome**, un sistema auto-hospedable de gestión de inventario doméstico y profesional, multi-colección (multi-tenant), distribuido como un **único binario estático en Go con la SPA Nuxt embebida** (`//go:embed`), acompañado de un microservicio sidecar opcional de IA en Node.js (`bravohome-ai`).

### Principios Invariantes de Implementación
1. **Clean Architecture Estricta (Regla de Dependencias e Inversión de Dependencias)**:
   - Todas las dependencias de código fuente deben apuntar exclusivamente **hacia dentro**: `Infrastructure/Frameworks -> Adapters (Inbound/Outbound) -> Application (Use Cases & Ports) -> Domain (Entities & Value Objects)`.
   - La capa `internal/domain` **no puede importar** ningún framework ni librería de I/O (`ent`, `chi`, `net/http`, `sql`, `gocloud.dev`, `melody`, `shoutrrr`, `zerolog`).
   - La capa `internal/application` define todos los **Puertos de Entrada** (`ports/in`) y **Puertos de Salida** (`ports/out`, incluyendo `UnitOfWork` para transacciones atómicas) y desconoce los detalles de SQLite, PostgreSQL, HTTP, Meilisearch o Gemini.
   - El frontend sigue la misma separación: `domain/` (modelos y reglas puras) ← `application/` (casos de uso, stores, composables) ← `adapters/` (HTTP/WS/BLE/Storage) ← `ui/` (páginas y componentes).
2. **Modelo Unificado de Entidades (`Entity`)**: Tanto los artículos (*Items*) como las ubicaciones (*Locations*) se almacenan en la misma tabla `entities` diferenciados por `entity_types.is_location`. No crees tablas separadas `items` y `locations`.
3. **Doble Soporte de Base de Datos**: Todo cambio de esquema requiere migraciones **idénticas en funcionalidad** para **SQLite3** (driver CGO-free `modernc.org/sqlite` con WAL, FK activas y función escalar `bh_fold`) y **PostgreSQL** (`pgx/v5`).
4. **Seguridad por Diseño (OWASP + NIST + MITRE ATT&CK + SDL/SAMM)**:
   - Sesiones con tokens opacos con estado en BD (SHA-256), nunca JWT sin revocación; cookies `HttpOnly`, `Secure`, `SameSite=Lax/Strict`.
   - API Keys estáticas (`bh_...`) almacenadas con HMAC-SHA256 usando un *pepper* obligatorio de servidor (`>= 32` bytes), aceptadas exclusivamente en `Authorization: Bearer`.
   - Contraseñas alineadas a **NIST SP 800-63B** (mín. 12 caracteres recomendados en registro, passphrases hasta 128 chars, sin reglas arbitrarias de composición) cifradas con **Argon2id** (`m=65536 KiB, t=3, p=2, salt=16B, key=32B`), comparación en tiempo constante e igualación temporal anti-enumeración.
   - Protección SSRF estricta (incl. DNS64/NAT64 y metadatos cloud) en Notifiers, descargador de fotos de IA y cliente Meilisearch; sanitización XSS/SVG, protección contra Zip Slip y *CSV Formula Injection*, y defensa contra *Prompt Injection* (**OWASP LLM Top 10**).
   - Auditoría de seguridad estructurada (sin PII ni secretos) y pipeline **DevSecOps** con gates obligatorios (SAST, SCA, secret scanning, fuzzing, SBOM, Trivy, DAST ZAP y firma Cosign).
5. **Identidad Visual (Apple Liquid Glass — iOS 26 / macOS Tahoe)**: Interfaz diseñada bajo el lenguaje óptico **Apple Liquid Glass** con capas translúcidas multicapa (`backdrop-filter: blur(24px) saturate(180%)`), bordes especulares direccionales de `1px`, geometría *squircle* (`24px`–`32px`), dock de navegación flotante en píldora, micro-interacciones con física de resorte y conmutador instantáneo entre **Light Glass (`bravohome`)** y **Dark Glass (`glassdark`)** (más 29 temas HSL opcionales) y soporte PWA instalable.
6. **Generación de Código Estricta**: Nunca edites manualmente los artefactos generados por Ent (`backend/internal/adapters/outbound/persistence/ent/gen/`) ni los contratos TypeScript generados por Swagger (`frontend/adapters/api/types/data-contracts.ts`).
7. **Cero Dependencias Externas en `bravohome-ai`**: El proxy sidecar opcional debe ejecutarse en `node:22-alpine` usando exclusivamente APIs nativas de Node.js, aplicando las mismas guardias SSRF y validación de salida.

---

## 1. Stack Tecnológico Exacto y Matriz de Dependencias

### 1.1 Backend (`backend/`)
| Capa | Tecnología / Paquete | Versión / Detalle |
|---|---|---|
| Lenguaje | Go | `1.27.0` (`CGO_ENABLED=0` en producción) |
| Router HTTP | `github.com/go-chi/chi/v5` + `github.com/hay-kot/httpkit` | `v5.5.0` / `v0.0.11` (`errchain`, `graceful`, `server`) |
| Listener Multi-transporte | `go.balki.me/anyhttp` | `v0.5.2` (TCP, `unix://`, `sysd://`) |
| ORM | `entgo.io/ent` | `v0.14.6` (schema-first) |
| Migraciones | `github.com/pressly/goose/v3` | `v3.29.0` (SQL + Go embebidas para `sqlite3` y `postgres`) |
| Drivers SQL | `modernc.org/sqlite` (`v1.60.1`) + `github.com/jackc/pgx/v5` (`v5.11.0`) | Wrapper `internal/infrastructure/sqlite` registra `"sqlite3"`, activa `PRAGMA foreign_keys = ON` y registra `bh_fold(text)` |
| Criptografía y Auth | `golang.org/x/crypto` (`v0.58.0`), `github.com/coreos/go-oidc/v3` (`v3.21.0`), `golang.org/x/oauth2` (`v0.37.0`), `github.com/go-jose/go-jose/v4` (`v4.1.5`) | Argon2id + OIDC PKCE S256 + opaque tokens + HMAC-SHA256 API keys |
| Validación | `github.com/go-playground/validator/v10` (`v10.30.5`), `github.com/gorilla/schema` (`v1.4.1`) | Validación de structs y decodificación de query params |
| OpenAPI | `github.com/swaggo/swag` (`v1.16.6`), `github.com/swaggo/http-swagger/v2` (`v2.0.2`) | OpenAPI 3 JSON/YAML + Swagger UI en `/swagger/*` |
| Observabilidad | `go.opentelemetry.io/otel` (`v1.47.0`), `otelchi`, `otelsql`, `rs/zerolog` (`v1.35.1`), `gopsutil/v4` | Trazas, métricas y logs OTLP gRPC/HTTP + puente zerolog |
| Blob Storage y PubSub | `gocloud.dev` (`v0.47.0`) | `fileblob`, `s3blob`, `gcsblob`, `azureblob`, `memblob`; `mempubsub`, SQS, AzureSB, GCP, Kafka, NATS, RabbitMQ |
| Búsqueda | Motor SQL nativo + `github.com/meilisearch/meilisearch-go` (`v0.36.3`) | Dual intercambiable vía `BRAVOHOME_SEARCH_DRIVER` |
| Realtime y Notificaciones | `github.com/olahol/melody` (`v1.4.0`), `github.com/nicholas-fedor/shoutrrr` (`v0.22.0`), `net/smtp` | WebSockets por tenant + alertas de mantenimiento + SMTP |
| Imagen y Hashing | `imagemeta` (EXIF), `gen2brain/{avif,heic,jpegxl,webp}`, `x/image/draw`, `bild`, `zeebo/blake3` | Decodificación multi-formato, corrección EXIF, thumbnails, dedup BLAKE3 |
| Etiquetas, PDF y QR | `codeberg.org/go-pdf/fpdf`, `boombuler/barcode`, `skip2/go-qrcode`, `yeqown/go-qrcode/v2`, `golang/freetype` | Render PNG/PDF de plantillas Fabric.js, 7 formatos de barras, QR con logo |
| Config y CSV | `github.com/ardanlabs/conf/v3` (`v3.13.0`), `github.com/gocarina/gocsv`, `google/uuid`, `samber/lo` | Prefijo `BRAVOHOME`, carga `.env` y expansión `BRAVOHOME_*_FILE` |

### 1.2 Frontend (`frontend/`)
| Capa | Tecnología / Paquete | Versión / Detalle |
|---|---|---|
| Framework SPA | **Nuxt `4.4.7`** (`ssr: false`, `nuxt generate`), **Vue `3.5.43`**, **Vue Router `^4.6.4`**, **Vite `^7.3.6`**, **TypeScript `5.9.2`** | Gestor de paquetes `pnpm@10.28.0`; `components: { dirs: [] }` (imports explícitos) |
| Estado y Utilidades | **Pinia `^3.0.4`** (`@pinia/nuxt`), **VueUse `^13.9.0`** (`@vueuse/core`, `@vueuse/router`), `fuzzysort` (`^3.1.0`) | 3 stores Pinia + 22 composables |
| Estilos y UI | **Tailwind CSS `^3.4.19`**, **shadcn-vue `2.2.0`** sobre **Reka UI `2.7.0`**, `vaul-vue`, `vue-sonner`, `cva`, `tailwind-merge` | 31 temas HSL + diseño *BravoHome Glass* |
| Iconos | `unplugin-icons` + `@iconify-json/mdi` (`~icons/mdi/*`) + `lucide-vue-next` (`^0.542.0`) | + búsqueda dinámica en `api.iconify.design` |
| Tablas y Fechas | `@tanstack/vue-table` (`^8.21.3`), `@vuepic/vue-datepicker` (`^11.0.3`), `date-fns` (`^4.4.0`) | Sin librería de gráficos (KPIs con `StatCard`) |
| Editor de Etiquetas | **`fabric` (`^7.4.0`)** (Fabric.js v7) | Canvas HTML5 a escala física mm/in (96 DPI) |
| Escáner QR / Barras / AR | `@zxing/library` (`^0.21.3`) + `barcode-detector` (`^3.2.2` en Web Worker) | Escáner modal + overlay AR 3D con homografía `matrix3d` |
| Markdown e i18n | `markdown-it` + `@mdit/plugin-img-size` + `dompurify`; `vue-i18n` (`^11.4.12`) + `intl-messageformat` | 44 archivos de idioma + ICU MessageFormat |
| PWA y Hardware | `@vite-pwa/nuxt` (`^1.1.1`) Workbox `NetworkFirst`; **Web Bluetooth API** | Driver BLE para impresora **Supvan T50M Pro** |
| Telemetría y Testing | `@opentelemetry/sdk-trace-web` (condicional); **Vitest `^3.2.7`** + **Playwright `^1.63.0`** | Tests unitarios, integración API, E2E y upgrade |

### 1.3 Sidecar Opcional `bravohome-ai/`
- **Runtime**: `node:22-alpine`, **0 dependencias npm** (sin `package.json`), usuario no-root `node`, puerto interno `8080` (mapeado `7746:8080`).

---

## 2. Especificación UML 2.5 Completa

### 2.1 Diagrama de Casos de Uso y Actores (UML Use Case Overview)

```mermaid
flowchart LR
  subgraph Actores
    Anon["Usuario Anónimo"]
    Member["Miembro de Colección (role: user)"]
    Owner["Propietario de Colección (role: owner)"]
    ExtAI["Google Gemini + Cloud Vision"]
    ExtOIDC["Proveedor OIDC / IdP"]
    ExtPrinter["Impresora BLE Supvan / CLI Print"]
    ExtNotif["Shoutrrr Webhooks / SMTP"]
  end

  subgraph Auth["Autenticación y Perfil"]
    UC1["Iniciar Sesión Local / OIDC PKCE"]
    UC2["Registrarse / Aceptar Invitación"]
    UC3["Recuperar y Restablecer Contraseña"]
    UC4["Gestionar API Keys, Idioma, Temas y Preferencias"]
  end

  subgraph Inventory["Inventario Unificado"]
    UC5["CRUD Entidades (Items y Ubicaciones)"]
    UC6["Organizar Jerarquía Padre/Hijo y Override de Ubicación"]
    UC7["Gestionar Etiquetas Jerárquicas (Tags max profundidad 5)"]
    UC8["Adjuntar Fotos/Documentos con Thumbnails EXIF"]
    UC9["Búsqueda Avanzada, Campos Personalizados y Saved Searches"]
    UC10["Catalogar con IA (Texto Gemini / Foto Cloud Vision + Gemini)"]
    UC11["Escanear Códigos de Barras, QR y Modo AR 3D"]
  end

  subgraph Labels["Etiquetado, Mantenimiento y Plantillas"]
    UC12["Diseñar Plantillas Visuales de Etiquetas (Fabric.js)"]
    UC13["Imprimir Etiquetas (PDF/PNG, Lote, Rango AssetID, CLI, BLE)"]
    UC14["Gestionar Plantillas de Artículos y Mantenimientos"]
  end

  subgraph Admin["Administración de Colección"]
    UC15["Gestionar Miembros, Invitaciones y Tipos de Entidad"]
    UC16["Configurar Notifiers y Moneda"]
    UC17["Importar/Exportar CSV y Backup/Restore ZIP"]
    UC18["Acciones de Mantenimiento y Wipe Inventory"]
  end

  Anon --> UC1
  Anon --> UC2
  Anon --> UC3
  Member --> UC4
  Member --> UC5
  Member --> UC6
  Member --> UC7
  Member --> UC8
  Member --> UC9
  Member --> UC10
  Member --> UC11
  Member --> UC12
  Member --> UC13
  Member --> UC14
  Owner --> Member
  Owner --> UC15
  Owner --> UC16
  Owner --> UC17
  Owner --> UC18

  UC1 --> ExtOIDC
  UC3 --> ExtNotif
  UC10 --> ExtAI
  UC13 --> ExtPrinter
  UC14 --> ExtNotif
  UC16 --> ExtNotif
```

---

### 2.2 Diagrama de Clean Architecture y Regla de Dependencias (Ports & Adapters)

```mermaid
flowchart TB
  subgraph Infra["Capa 4: Frameworks, Drivers & Composition Root (cmd/, infrastructure/)"]
    Main["cmd/bravohome/main.go (DI Container)"]
    HTTPFw["Chi v5 + SecurityHeaders + RateLimiter + OTel"]
    DBFw["Ent ORM + SQLite3 WAL / PostgreSQL"]
    ExtFw["gocloud.dev Blob/PubSub + Melody WS + Gemini + Vision + Shoutrrr"]
  end

  subgraph Adapters["Capa 3: Interface Adapters (internal/adapters/)"]
    InHTTP["Inbound: HTTP V1 Controllers & DTO Mappers"]
    InWS["Inbound: WebSocket Hub & CLI & PubSub Workers"]
    OutRepo["Outbound: Ent Repositories & UnitOfWork"]
    OutSearch["Outbound: DatabaseSearch / Meilisearch"]
    OutSec["Outbound: Argon2id / HMAC / OIDC PKCE / SSRF Guard"]
    OutAI["Outbound: Gemini / Cloud Vision / Barcode / LabelMaker"]
  end

  subgraph Application["Capa 2: Application Business Rules (internal/application/)"]
    PortsIn["Ports In (UseCase Interfaces)"]
    UseCases["Use Cases (Auth, Entities, Groups, Tags, Exports, Labels, AI, Maintenance)"]
    PortsOut["Ports Out (Repository, SearchEngine, BlobStore, EventBus, AIEnricher, Notifier, Hasher)"]
    PortsIn --> UseCases
    UseCases --> PortsOut
  end

  subgraph Domain["Capa 1: Enterprise Business Rules (internal/domain/) - CERO IMPORTS EXTERNOS"]
    Entities["Entidades Puras (Entity, Group, User, Tag, Attachment, LabelTemplate, Export...)"]
    VOs["Value Objects (AssetID, TenantID, DateOnly, Role, IconRef)"]
    Rules["Invariantes (Location Override, Tag Max Depth 5, Anti-Cycle, Quota Rules)"]
  end

  Main --> Adapters
  Main --> Application
  HTTPFw --> InHTTP
  InHTTP --> PortsIn
  InWS --> PortsIn
  UseCases --> Domain
  OutRepo -. "implements" .-> PortsOut
  OutSearch -. "implements" .-> PortsOut
  OutSec -. "implements" .-> PortsOut
  OutAI -. "implements" .-> PortsOut
  OutRepo --> DBFw
  OutAI --> ExtFw
  OutSearch --> DBFw
  OutSearch --> ExtFw
```

---

### 2.3 Diagrama de Arquitectura de Componentes (UML Component Diagram)

```mermaid
flowchart TB
  subgraph Client["Navegador / PWA Cliente (Clean Frontend)"]
    SPA["BravoHome SPA (Nuxt 4 + Vue 3 + Pinia)"]
    LabelCanvas["Editor Fabric.js v7"]
    ARWorker["Web Worker (BarcodeDetector WASM + Homography)"]
    BLEDriver["Adapter Web Bluetooth (Supvan T50M Pro)"]
    InjectJS["bravohome-ai inject.js (Opcional vía :7746)"]
    SPA --- LabelCanvas
    SPA --- ARWorker
    SPA --- BLEDriver
  end

  subgraph Sidecar["Sidecar Opcional: bravohome-ai (:7746 -> 8080)"]
    Proxy["Reverse Proxy HTTP/WS + HTML Injector"]
    AIEndpoint["POST /__ai/fill + SSRF-Safe Image Fetcher"]
    Proxy --> AIEndpoint
  end

  subgraph Backend["Binario Único Go: BravoHome API (:7745)"]
    StaticSPA["Embedded Static SPA (//go:embed)"]
    Router["Inbound: Chi v5 + SecurityHeaders + RateLimiters + OTel"]
    AuthMW["Inbound: Auth / Tenant / Owner / Role Middleware"]
    Handlers["Inbound Adapters: V1 Controllers (25 handlers)"]
    UseCases["Application: Use Cases & Ports (Auth, Group, Entities, Exports, AI, Labels)"]
    DomainCore["Domain: Pure Entities, Value Objects & Invariants"]
    OutAdapters["Outbound Adapters: Ent Repos, LabelMaker, SSRF Guard, AI Clients"]
    SearchPort["Port: SearchEngine (SQL / Meilisearch)"]
    EventBus["Port: EventPublisher (chan 100)"]
    WSHub["Inbound/Outbound: Melody WS Hub (/v1/ws/events)"]
    Scheduler["Inbound Workers: Recurring Tasks + PubSub Consumers"]

    Router --> StaticSPA
    Router --> AuthMW --> Handlers
    Handlers --> UseCases
    UseCases --> DomainCore
    UseCases --> OutAdapters
    UseCases --> SearchPort
    UseCases --> EventBus
    EventBus --> WSHub
    EventBus --> SearchPort
    Scheduler --> UseCases
  end

  subgraph Persistence["Persistencia e Infraestructura"]
    DB[("SQLite3 WAL (modernc) o PostgreSQL (pgx)")]
    Blob[("Blob Storage (gocloud.dev: Local/S3/GCS/Azure)")]
    PubSub[("PubSub (mem/SQS/NATS/Kafka/Rabbit)")]
    Meili[("Meilisearch (Opcional)")]
  end

  subgraph External["Servicios Externos"]
    Gemini["Google Gemini API (Search Grounding)"]
    Vision["Google Cloud Vision API (WEB_DETECTION)"]
    Iconify["Iconify API (api.iconify.design)"]
    BarcodeAPIs["UPCItemDB / BarcodeSpider / OpenFoodFacts"]
    OIDC["Proveedor OIDC"]
    Shoutrrr["Shoutrrr / SMTP"]
    OTelCol["OTel Collector + Audit Logs"]
  end

  SPA -- "REST + WS (bh-auth)" --> Router
  InjectJS -- "HTTP/WS vía :7746" --> Proxy
  Proxy -- "Backend :7745" --> Router
  AIEndpoint --> Gemini

  OutAdapters --> DB
  SearchPort --> DB
  SearchPort --> Meili
  OutAdapters --> Blob
  Scheduler --> PubSub
  OutAdapters --> Gemini
  OutAdapters --> Vision
  OutAdapters --> Iconify
  OutAdapters --> BarcodeAPIs
  OutAdapters --> OIDC
  OutAdapters --> Shoutrrr
  Router --> OTelCol
```

---

### 2.4 Diagrama de Clases de Dominio y Entidad-Relación (19 Esquemas Ent)

#### Diagrama ER Completo (`erDiagram`)

```mermaid
erDiagram
  USER {
    uuid id PK
    string name
    string email UK
    string password
    bool is_superuser
    time activated_on
    string oidc_issuer
    string oidc_subject
    uuid default_group_id
    json settings
    time created_at
    time updated_at
  }

  GROUP {
    uuid id PK
    string name
    string currency
    time created_at
    time updated_at
  }

  USER_GROUP {
    uuid user_id PK,FK
    uuid group_id PK,FK
    enum role "user | owner"
  }

  GROUP_INVITATION_TOKEN {
    uuid id PK
    uuid group_id FK
    bytes token UK
    time expires_at
    int uses
  }

  AUTH_TOKENS {
    uuid id PK
    uuid user_id FK
    bytes token UK
    time expires_at
  }

  AUTH_ROLES {
    int id PK
    uuid token_id FK
    enum role "admin | user | attachments"
  }

  API_KEY {
    uuid id PK
    uuid user_id FK
    string name
    bytes token UK
    time expires_at
    time last_used_at
  }

  PASSWORD_RESET_TOKENS {
    uuid id PK
    uuid user_id FK
    bytes token UK
    time expires_at
    time used_at
  }

  ENTITY_TYPE {
    uuid id PK
    uuid group_id FK
    uuid default_template_id FK
    string name
    string description
    bool is_location
    string icon
  }

  ENTITY {
    uuid id PK
    uuid group_id FK
    uuid entity_type_id FK
    uuid parent_id FK
    uuid location_id FK
    string name
    string description
    string icon
    string import_ref
    string notes
    float quantity
    bool insured
    bool archived
    int64 asset_id
    bool sync_child_entity_locations
    string serial_number
    string model_number
    string manufacturer
    bool lifetime_warranty
    time warranty_expires
    text warranty_details
    time purchase_date
    string purchase_from
    float purchase_price
    time sold_date
    string sold_to
    float sold_price
    string sold_notes
  }

  ENTITY_FIELD {
    uuid id PK
    uuid entity_id FK
    string name
    string description
    enum type "text | number | boolean | time"
    string text_value
    int number_value
    bool boolean_value
    time time_value
  }

  ENTITY_TEMPLATE {
    uuid id PK
    uuid group_id FK
    uuid location_id FK
    string name
    string description
    string notes
    float default_quantity
    bool default_insured
    string default_name
    text default_description
    string default_manufacturer
    string default_model_number
    bool default_lifetime_warranty
    text default_warranty_details
    bool include_warranty_fields
    bool include_purchase_fields
    bool include_sold_fields
    json default_tag_ids
  }

  TEMPLATE_FIELD {
    uuid id PK
    uuid entity_template_id FK
    string name
    string description
    enum type "text | number | boolean | time"
    string text_value
    int number_value
    bool boolean_value
    time time_value
  }

  ATTACHMENT {
    uuid id PK
    uuid entity_id FK
    uuid thumbnail_id FK
    enum type "photo | manual | warranty | attachment | receipt | thumbnail"
    bool primary
    string title
    string path
    string mime_type
  }

  TAG {
    uuid id PK
    uuid group_id FK
    uuid parent_id FK
    string name
    string description
    string color
    string icon
  }

  MAINTENANCE_ENTRY {
    uuid id PK
    uuid entity_id FK
    time date
    time scheduled_date
    string name
    string description
    float cost
  }

  NOTIFIER {
    uuid id PK
    uuid group_id FK
    uuid user_id FK
    string name
    string url
    bool is_active
  }

  EXPORT {
    uuid id PK
    uuid group_id FK
    enum kind "export | import"
    enum status "pending | running | completed | failed"
    int progress
    string artifact_path
    int64 size_bytes
    string error
  }

  LABEL_TEMPLATE {
    uuid id PK
    uuid group_id FK
    uuid owner_id FK
    string name
    string description
    float width
    float height
    string preset
    bool is_shared
    json canvas_data
    string output_format
    int dpi
    json sheet_layout
    float offset_x
    float offset_y
  }

  USER ||--o{ USER_GROUP : "belongs"
  GROUP ||--o{ USER_GROUP : "has_members"
  USER ||--o{ AUTH_TOKENS : "sessions"
  AUTH_TOKENS ||--|| AUTH_ROLES : "role"
  USER ||--o{ API_KEY : "owns"
  USER ||--o{ PASSWORD_RESET_TOKENS : "resets"
  USER ||--o{ NOTIFIER : "creates"
  USER ||--o{ LABEL_TEMPLATE : "owns"

  GROUP ||--o{ GROUP_INVITATION_TOKEN : "invites"
  GROUP ||--o{ ENTITY_TYPE : "defines"
  GROUP ||--o{ ENTITY : "contains"
  GROUP ||--o{ TAG : "organizes"
  GROUP ||--o{ ENTITY_TEMPLATE : "templates"
  GROUP ||--o{ NOTIFIER : "notifies"
  GROUP ||--o{ EXPORT : "jobs"
  GROUP ||--o{ LABEL_TEMPLATE : "shared_labels"

  ENTITY_TYPE ||--o{ ENTITY : "classifies (Restrict)"
  ENTITY_TYPE }o--o| ENTITY_TEMPLATE : "default_template"

  ENTITY }o--o| ENTITY : "parent / children"
  ENTITY }o--o| ENTITY : "location override"
  ENTITY ||--o{ ENTITY_FIELD : "fields (Cascade)"
  ENTITY ||--o{ ATTACHMENT : "attachments (Cascade)"
  ENTITY ||--o{ MAINTENANCE_ENTRY : "maintenance (Cascade)"
  ENTITY }o--o{ TAG : "tag_entities (M:N)"
  ENTITY_TEMPLATE }o--o| ENTITY : "default_location"
  ENTITY_TEMPLATE ||--o{ TEMPLATE_FIELD : "fields (Cascade)"
  ATTACHMENT }o--o| ATTACHMENT : "thumbnail (1:1)"
  TAG }o--o| TAG : "parent / children (max depth 5)"
```

#### Diagrama de Clases Clean Architecture: Casos de Uso, Puertos y Adaptadores (`classDiagram`)

```mermaid
classDiagram
  class EntityUseCase {
    -uow UnitOfWork
    -repo EntityRepository
    -search SearchEngine
    -blobs BlobStore
    -bus EventPublisher
    -audit SecurityAuditLogger
    +Create(ctx, tenant, cmd) Entity
    +Update(ctx, tenant, cmd) Entity
    +Search(ctx, tenant, query) PageResult
    +ImportCSV(ctx, tenant, reader) error
  }

  class UnitOfWork {
    <<interface>>
    +WithinTx(ctx, fn) error
  }

  class EntityRepository {
    <<interface>>
    +FindByID(ctx, gid, id) Entity
    +Save(ctx, gid, entity) Entity
    +Tree(ctx, gid, withItems) []TreeNode
  }

  class SearchEngine {
    <<interface>>
    +Search(ctx, gid, query) []uuid.UUID
    +IndexGroup(ctx, gid) error
  }

  class BlobStore {
    <<interface>>
    +Put(ctx, key, r) string
    +Get(ctx, key) ReadCloser
    +Delete(ctx, key) error
  }

  class AIEnricher {
    <<interface>>
    +LookupByText(ctx, req) ProductSuggestion
    +LookupByPicture(ctx, req) PictureSuggestion
  }

  class EventPublisher {
    <<interface>>
    +Publish(topic, gid)
    +Subscribe(topic, fn)
  }

  class SecurityAuditLogger {
    <<interface>>
    +Record(ctx, event, actor, tenant, outcome)
  }

  class EntEntityRepository {
    -client *ent.Client
  }

  class DatabaseSearchAdapter {
    -db *sql.DB
  }

  class MeilisearchAdapter {
    -client ServiceManager
    -debounceMap map
  }

  class GoCloudBlobAdapter {
    -bucket *blob.Bucket
  }

  class GeminiVisionAdapter {
    -httpClient *http.Client
    -ssrfDialer PublicOnlyDialer
  }

  EntityUseCase --> UnitOfWork
  EntityUseCase --> EntityRepository
  EntityUseCase --> SearchEngine
  EntityUseCase --> BlobStore
  EntityUseCase --> EventPublisher
  EntityUseCase --> SecurityAuditLogger
  EntityRepository <|.. EntEntityRepository
  SearchEngine <|.. DatabaseSearchAdapter
  SearchEngine <|.. MeilisearchAdapter
  BlobStore <|.. GoCloudBlobAdapter
  AIEnricher <|.. GeminiVisionAdapter
  MeilisearchAdapter --> EventPublisher : subscribes (2s debounce)
```

---

### 2.5 Diagramas de Secuencia Críticos (UML Sequence Diagrams)

#### Secuencia 1: Autenticación Dual (Login Local / OIDC PKCE) y Resolución Multi-Tenant

```mermaid
sequenceDiagram
  actor U as Usuario (SPA)
  participant MW as Chi Middleware (RateLimit + Auth + Tenant)
  participant Auth as V1 AuthController / OIDC Provider
  participant DB as Ent ORM (SQLite/Postgres)
  participant IdP as Proveedor OIDC

  alt Login Local (POST /api/v1/users/login)
    U->>MW: POST /v1/users/login {username, password, stayLoggedIn}
    MW->>MW: authLimiter (5 fallos/min, backoff exp 10s..5m)
    MW->>Auth: HandleLogin()
    Auth->>DB: Buscar User por email (si no existe: dummy Argon2id)
    Auth->>Auth: Verificar Argon2id (comparación en tiempo constante)
    Auth->>DB: Crear 2 AuthTokens (SHA-256): rol "user" + rol "attachments" (TTL 7d o 28d)
    Auth-->>U: 200 {token, attachmentToken, expiresAt} + Set-Cookie (bh.auth.token HttpOnly, bh.auth.remember, bh.auth.session=true, bh.auth.attachment_token)
  else Login OIDC PKCE (GET /api/v1/users/login/oidc)
    U->>Auth: GET /v1/users/login/oidc
    Auth-->>U: 302 IdP (state, nonce, PKCE S256) + Cookies HttpOnly (oidc_state, oidc_nonce, oidc_pkce_verifier)
    U->>IdP: Autenticación usuario
    IdP-->>U: 302 /api/v1/users/login/oidc/callback?code=...&state=...
    U->>Auth: Callback con cookies + code + state
    Auth->>IdP: Intercambio code + PKCE verifier + UserInfo
    Auth->>Auth: Verificar firma IDToken, nonce, email_verified, allowed_groups
    Auth->>DB: Upsert User por (oidc_issuer, oidc_subject) + crear 2 AuthTokens (28d)
    Auth-->>U: 302 /home + Set-Cookie sesión
  end

  Note over U,DB: Petición Autenticada Posterior
  U->>MW: GET /v1/entities + Cookie bh.auth.token (o Bearer bh_...) + Header X-Tenant
  MW->>DB: Validar SHA-256(auth_tokens) o HMAC-SHA256(pepper, api_keys)
  MW->>MW: Resolver GID (X-Tenant -> ?tenant -> user.defaultGroupId) y validar GID ∈ user.groupIds
  MW->>DB: Ejecutar consulta filtrada por group_id = GID
  DB-->>U: 200 EntityListResult
```

#### Secuencia 2: Catálogo Asistido por IA Nativo ("Picture to AI" + "Get info with AI")

```mermaid
sequenceDiagram
  actor U as Usuario (Entity/CreateModal.vue)
  participant API as Inbound HTTP + AIUseCase + GeminiVisionAdapter
  participant Vision as Google Cloud Vision API
  participant Gemini as Google Gemini API (v1beta + google_search)
  participant Web as Tienda / Fabricante (HTTP SSRF-Safe)

  alt Flujo "Picture to AI"
    U->>API: POST /v1/products/picture-lookup {image: base64(<=8MB), currency, existingTags, language}
    API->>Vision: POST /v1/images:annotate (WEB_DETECTION)
    Vision-->>API: bestGuessLabels, webEntities (max 8), pagesWithMatchingImages (max 5)
    alt Sin coincidencias
      API-->>U: 422 Unprocessable Entity
    end
  end

  Note over API,Gemini: Enriquecimiento directo ("Get info with AI") o post-Vision
  API->>Gemini: POST /v1beta/models/{model}:generateContent (temperature 0.2, tool google_search)
  Gemini-->>API: JSON producto {name, description, manufacturer, modelNumber, tags, price, imageUrls, productPageUrls} + groundingChunks
  API->>API: Normalizar precio (2 decimales) y parsear JSON estricto
  loop Hasta encontrar 1 foto válida (5KB..8MB, no SVG)
    API->>Web: GET via publicOnlyDialer (bloquea loopback/RFC1918/bogon/metadata)
    alt URL directa imageUrls falla
      API->>Web: GET HTML productPageUrls/sources (<=2MB) y extraer og:image / twitter:image / landingImage
    end
  end
  API-->>U: 200 {name, description, manufacturer, modelNumber, tags, purchasePrice, purchaseFrom, imageBase64, sources, vision?}
  U->>U: Autocompletar CreateModal (nombre, descripción, precio, tienda, etiquetas, foto)
```

#### Secuencia 3: Sidecar Opcional `bravohome-ai` (Proxy Inyector + Backfill Post-Creación)

```mermaid
sequenceDiagram
  actor B as Navegador (:7746)
  participant AI as bravohome-ai server.js (:8080)
  participant BH as BravoHome (:7745)
  participant G as Google Gemini API

  B->>AI: GET /home
  AI->>BH: Proxy GET /home (sin Accept-Encoding)
  BH-->>AI: 200 text/html
  AI-->>B: HTML con script "/__ai/inject.js" (defer) inyectado antes de /head

  Note over B: MutationObserver detecta [role=dialog] con #photo-uploader
  B->>BH: (vía proxy) GET /api/v1/tags
  B->>AI: POST /__ai/fill {prompt, tags}
  AI->>BH: GET /api/v1/users/self (reenvía Cookie + Authorization)
  BH-->>AI: 200 OK (sesión válida)
  AI->>G: POST generateContent + google_search
  G-->>AI: JSON + groundingChunks
  AI->>AI: Descarga foto (directa -> og:image/twitter:image) -> base64 dataUrl
  AI-->>B: 200 {name, description, manufacturer, modelNumber, tags, price, image, sources}
  B->>B: Inyecta valores en inputs Vue (native value setter + input/change) y #photo-uploader (DataTransfer)
  B->>BH: Submit formulario Create Item
  loop Polling hasta 30s (1s intervalo)
    B->>BH: GET /api/v1/entities?q={name}&pageSize=50
  end
  B->>BH: GET /api/v1/entities/{id} -> PUT /api/v1/entities/{id} (backfill purchasePrice, purchaseFrom, manufacturer, modelNumber)
```

#### Secuencia 4: Sincronización en Tiempo Real (WebSocket + Meilisearch + 3-Way Merge de Preferencias)

```mermaid
sequenceDiagram
  participant TabA as Navegador Pestaña A
  participant API as Backend API + Services
  participant Bus as EventBus
  participant Meili as MeilisearchEngine
  participant WS as Melody WS (/v1/ws/events)
  participant TabB as Navegador Pestaña B

  TabA->>API: POST/PUT/DELETE /v1/entities (o /v1/users/self/settings)
  API->>Bus: Publish("entity.mutation" o "user.mutation", GID)
  par Reindexado Asíncrono
    Bus->>Meili: Notifica mutación de GID
    Meili->>Meili: Debounce 2s -> reindexar grupo y podar obsoletos
  and Broadcast WebSocket
    Bus->>WS: Filtrar sesiones con session.GID == GID
    WS-->>TabB: {"event":"entity.mutation"} (ping cada 10s)
  end
  TabB->>TabB: Throttle 500-1000ms -> refrescar Pinia Store o 3-way merge de preferencias
```

#### Secuencia 5: Impresión Térmica Bluetooth BLE (Supvan T50M Pro)

```mermaid
sequenceDiagram
  actor U as Usuario (PrintButton.vue)
  participant Driver as use-supvan-printer.ts
  participant Canvas as Offscreen/HTML5 Canvas
  participant BLE as Supvan T50M Pro (GATT ...1910)

  U->>Driver: Conectar / Imprimir etiqueta (PNG del servidor)
  Driver->>BLE: navigator.bluetooth.requestDevice(service ...1910)
  Driver->>BLE: Suscribir Notify (...2b11) + Enviar CMD_STATUS_REQUEST (0x01)
  BLE-->>Driver: Batería + Ancho de cinta detectado
  Driver->>Canvas: Rasterizar a 203 DPI (máx 384 dots / 48mm)
  Driver->>Driver: Umbralizar a 1-bit monocromo (gray < 128 && a > 128) -> 48 bytes/fila -> Compresión RLE [count, byte]
  Driver->>BLE: Trama [0x7E, 0x5A, 0x09 (DENSITY), lenLE, density(1..5), XOR]
  Driver->>BLE: Trama [0x7E, 0x5A, 0x04 (PRINT_START), ...]
  loop Chunks de 512 bytes (BLE_MTU)
    Driver->>BLE: Trama [0x7E, 0x5A, 0x05 (PRINT_DATA), lenLE, payloadRLE, XOR]
  end
  Driver->>BLE: Trama [0x7E, 0x5A, 0x06 (PRINT_END + autoCut), ...]
  BLE-->>U: Etiqueta impresa y cortada
```

---

### 2.6 Diagramas de Estados (UML State Machine Diagrams)

#### Estados 1: Job Asíncrono de Exportación / Importación ZIP (`Export`)

```mermaid
stateDiagram-v2
  [*] --> pending : POST /v1/group/exports o /import (202)
  pending --> running : Worker PubSub toma el mensaje
  running --> running : Progreso 0..99% + event export/import.mutation
  running --> completed : ZIP generado o 10 tablas restauradas (100%)
  running --> failed : Error de validación, esquema o I/O
  completed --> purged : DELETE /exports/{id} o tarea diaria > 7 días
  failed --> purged : DELETE /exports/{id} o tarea diaria > 7 días
  purged --> [*]
```

#### Estados 2: Escáner AR con Detección en Web Worker y Homografía 3D (`pages/scanner-ar.vue`)

```mermaid
stateDiagram-v2
  [*] --> idle
  idle --> camera_active : getUserMedia(1080p rear)
  camera_active --> paused : document.visibilityState == hidden
  paused --> camera_active : document.visibilityState == visible
  camera_active --> worker_detecting : createImageBitmap (cada 50ms / 20fps)
  worker_detecting --> entity_resolving : QR coincide con /a/:id, /item/:id o /location/:id
  entity_resolving --> homography_projected : Entidad en caché (TTL 60s) -> LERP 0.6 + solveHomography -> CSS matrix3d
  homography_projected --> stale_evicted : > 1.5s sin detección (máx 10 tarjetas simultáneas)
  stale_evicted --> camera_active
  homography_projected --> [*] : Tap en tarjeta -> Navegar a ruta destino
```

#### Estados 3: Ciclo de Vida de Mantenimiento (`MaintenanceEntry`)

```mermaid
stateDiagram-v2
  [*] --> scheduled : scheduled_date definida, date == NULL
  [*] --> completed : date definida al crear
  scheduled --> notified : Tarea diaria 08:00 local envía vía Shoutrrr
  notified --> completed : Usuario marca completado (date = hoy)
  scheduled --> completed : Usuario marca completado
  completed --> [*]
```

---

### 2.7 Diagrama de Despliegue (UML Deployment Diagram)

```mermaid
flowchart TB
  subgraph Host["Servidor / NAS / Clúster Docker"]
    subgraph Net["Red Docker: bravohome_default"]
      C_BH["Contenedor: bravohome\nPuerto interno 7745 (mapeo 3100:7745)\nBinario Go estático + SPA embebida\nUsuario rootless/distroless 65532"]
      C_AI["Contenedor opcional: bravohome-ai\nPuerto interno 8080 (mapeo 7746:8080)\nNode 22 Alpine (USER node)"]
      C_PG[("Opcional: PostgreSQL 16+")]
      C_MS[("Opcional: Meilisearch v1.22\nPuerto 7700")]
      VOL[("Volumen /data\nbravohome.db (SQLite WAL)\nattachments / icons / exports")]
    end
  end

  subgraph ClientDev["Dispositivo Usuario (PC / Móvil)"]
    PWA["Navegador Chrome/Safari/Firefox\nBravoHome PWA + Service Worker"]
    CAM["Cámara (QR / AR / Picture-to-AI)"]
    BT["Web Bluetooth (BLE)"]
    PWA --- CAM
    PWA --- BT
  end

  PRN["Impresora Térmica Supvan T50M Pro\n(203 DPI, 48mm, BLE)"]

  PWA -- "HTTPS/HTTP :3100 o :7745" --> C_BH
  PWA -- "HTTP :7746 (con proxy AI)" --> C_AI
  C_AI -- "HTTP/WS http://bravohome:7745" --> C_BH
  C_BH --> VOL
  C_BH -. "Opcional BRAVOHOME_DATABASE_DRIVER=postgres" .-> C_PG
  C_BH -. "Opcional BRAVOHOME_SEARCH_DRIVER=meilisearch" .-> C_MS
  BT -- "GATT Service ...1910" --> PRN
```

### 2.8 Diagrama de Pipeline DevSecOps (SDL + OWASP SAMM + NIST SSDF)

```mermaid
flowchart LR
  subgraph Dev["1. Pre-Commit / Local (SDL)"]
    SecretScan["Gitleaks / TruffleHog"]
    Lint["gofumpt + golangci-lint (gosec) + ESLint"]
    ArchCheck["Arch Guard: 0 imports externos en domain/"]
  end

  subgraph CI["2. CI Build & Verification (SAMM Verification)"]
    SAST["SAST: Semgrep + gosec"]
    SCA["SCA: govulncheck + pnpm audit"]
    UnitInt["Unit + Integration (-race, SQLite + Postgres)"]
    Fuzz["Go Fuzzing (CSV, ZIP, SVG, JSON)"]
    E2E["Playwright E2E + Auth/Tenant Tests"]
  end

  subgraph Supply["3. Empaquetado y Supply Chain (NIST SSDF)"]
    Build["Docker Multi-Stage Distroless (CGO_ENABLED=0)"]
    SBOM["SBOM CycloneDX / SPDX (Syft)"]
    ContainerScan["Trivy / Grype (Fail on HIGH/CRITICAL)"]
    Sign["Firma Cosign + SLSA Provenance"]
  end

  subgraph Runtime["4. Pre-Prod & Runtime (NIST CSF 2.0)"]
    DAST["DAST Automatizado (OWASP ZAP)"]
    Deploy["Hardened Runtime (65532, RO rootfs, cap_drop ALL)"]
    Monitor["OTel Traces/Metrics + Security Audit Logs + Alerting"]
  end

  Dev --> CI --> Supply --> Runtime
```

---

## 3. Especificación Detallada del Modelo de Datos y Reglas de Negocio

### 3.1 Mixins de Ent (`backend/internal/adapters/outbound/persistence/ent/schema/`)
- **`BaseMixin`**: `id` (`UUID`, default `uuid.New`, PK), `created_at` (`Time`, Immutable, default `now`), `updated_at` (`Time`, default `now`, `UpdateDefault(now)`).
- **`DetailsMixin`**: `name` (`String`, MaxLen `255`, NotEmpty), `description` (`String`, MaxLen `1000`, Optional).
- **`GroupMixin{ref, field}`**: Edge obligatorio único hacia `Group` (con columna UUID explícita opcional).
- **`UserMixin{ref, field}`**: Edge obligatorio único hacia `User`.

### 3.2 Reglas de Negocio Críticas de Datos
1. **Entidades Unificadas y Override de Ubicación**:
   - Una `Entity` tiene dos autoreferencias opcionales: `parent` (jerarquía padre/hijo: una habitación dentro de otra, o un sub-artículo dentro de un artículo) y `location` (override disperso de ubicación).
   - **Regla de validación**: `location_id` solo puede establecerse cuando `parent_id` apunta a un artículo (`is_location == false`). Si `parent_id` es una ubicación o `NULL`, la ubicación se deriva directamente de `parent`.
   - Si `sync_child_entity_locations == true` al actualizar una entidad padre, se limpia el `location_id` override de sus hijos directos para que hereden la nueva ubicación.
   - `EntityType.entities` usa `OnDelete: Restrict` (no se puede borrar un tipo en uso).
2. **Etiquetas Jerárquicas (`Tag`)**:
   - Soportan `parent_id` recursivo con **profundidad máxima de 5 niveles** y validación anti-ciclos en repositorio y UI.
   - Al mostrar etiquetas de una entidad en el frontend, `tagStore.withAncestors()` agrega visualmente las etiquetas ancestro heredadas.
3. **Asset IDs**:
   - Campo `asset_id` (`int64`, default `0`), auto-incrementado por grupo si `BRAVOHOME_OPTIONS_AUTO_INCREMENT_ASSET_ID=true`.
   - Serialización externa con formato guionado de 6 dígitos: `000-001` (acepta tanto `000-001` como `1` en `/v1/assets/{id}` y `#1` en búsqueda).
   - Al arrancar el servidor, `ensureAssetIDs` rellena cualquier entidad con `asset_id == 0`.
4. **Búsqueda Insensible a Diacríticos en SQLite (`bh_fold`)**:
   - `internal/infrastructure/sqlite` registra la función escalar determinística `bh_fold(text)` usando normalización Unicode NFD + eliminación de marcas diacríticas + minúsculas, permitiendo búsquedas sin acentos en SQLite.
5. **Bootstrap de Nuevo Grupo Personal (`GroupBootstrapUseCase`)**:
   - Al registrar un usuario sin token de invitación (o crear un grupo), se crean automáticamente:
     - 2 `EntityType`: `"Item"` (`is_location=false`) y `"Location"` (`is_location=true`).
     - 8 Ubicaciones por defecto: `Living Room`, `Garage`, `Kitchen`, `Bedroom`, `Bathroom`, `Office`, `Attic`, `Basement`.
     - 6 Etiquetas por defecto: `Appliances`, `IOT`, `Electronics`, `Servers`, `General`, `Important`.
6. **Thumbnails de Adjuntos**:
   - Un thumbnail es un registro `Attachment` con `type="thumbnail"` y `entity_attachments = NULL`, vinculado al adjunto original mediante la relación 1:1 `attachment_thumbnail`.
7. **Campos Fecha-Solo (`types.Date`)**:
   - `purchase_date`, `sold_date`, `warranty_expires`, `date` y `scheduled_date` se almacenan/parsean como fechas UTC a medianoche (`YYYY-MM-DD`) evitando desplazamientos por zona horaria.
8. **Índices Obligatorios**:
   - `User`: Unique(`oidc_issuer`, `oidc_subject`).
   - `AuthTokens`, `APIKey`, `PasswordResetTokens`: índice en `token`; `APIKey` adicional en `user_id`.
   - `Entity`: índices en `name`, `manufacturer`, `model_number`, `serial_number`, `archived`, `asset_id`.
   - `EntityTemplate`: índice en `name`.
   - `Notifier`: índices en `user_id`, `(user_id, is_active)`, `group_id`, `(group_id, is_active)`.
   - `Export`: índices en `group_id`, `(group_id, status)`.
   - `LabelTemplate`: índices en `name`, `is_shared`, `preset`.

---

## 4. Arquitectura del Backend Go y Especificación Completa de APIs

### 4.1 Estructura de Directorios del Backend (Clean Architecture)
```text
backend/
├── cmd/
│   ├── bravohome/main.go               # Composition Root (DI manual, CLI reset-password, graceful runner)
│   ├── healthcheck/main.go             # Binario estático de healthcheck para imagen distroless
│   └── tools/typegen/main.go           # Generador auxiliar de tipos
├── internal/
│   ├── domain/                         # CAPA 1: CERO dependencias externas (solo stdlib Go)
│   │   ├── entity/                     # Entity, EntityType, EntityField, invariantes de ubicación/árbol
│   │   ├── identity/                   # User, Group, MembershipRole (owner|user), AuthToken, APIKey, PasswordPolicy
│   │   ├── taxonomy/                   # Tag (regla máx. profundidad 5 y anti-ciclos), EntityTemplate
│   │   ├── media/                      # Attachment, IconRef, validación de tipos seguros
│   │   ├── maintenance/                # MaintenanceEntry, reglas de programación/completado
│   │   ├── labeling/                   # LabelTemplate, SheetLayout, Dimensions, Placeholders
│   │   ├── transfer/                   # ExportJob, estados (pending|running|completed|failed)
│   │   ├── vo/                         # Value Objects: AssetID (000-001), TenantID, DateOnly, Email, CurrencyCode
│   │   └── errors.go                   # Errores de dominio tipados (ErrNotFound, ErrForbidden, ErrConflict, ErrValidation)
│   ├── application/                    # CAPA 2: Casos de uso + Puertos (depende SOLO de internal/domain)
│   │   ├── ports/
│   │   │   ├── in/                     # Interfaces de casos de uso (AuthUC, EntityUC, GroupUC, LabelUC, ExportUC, AIUC...)
│   │   │   └── out/                    # Interfaces de salida (UnitOfWork, 14 Repositories, SearchEngine, BlobStore, EventPublisher, Mailer, NotifierSender, AIEnricher, BarcodeLookup, IconFetcher, LabelRenderer, PasswordHasher, AuditLogger)
│   │   ├── usecases/                   # Implementación pura de casos de uso y orquestación transaccional
│   │   └── dto/                        # Commands, Queries y Responses inmutables (anti-BOPLA / mass-assignment)
│   ├── adapters/                       # CAPA 3: Adaptadores Inbound & Outbound
│   │   ├── inbound/
│   │   │   ├── http/                   # Chi v5 router, routes.go, middleware (Auth, Tenant, Owner, RateLimit, SecurityHeaders, OTel)
│   │   │   │   ├── v1/                 # 25 controladores HTTP + mapeadores DTO + anotaciones Swagger
│   │   │   │   ├── debughandlers/      # pprof/expvar solo en 127.0.0.1
│   │   │   │   └── static/{docs,public}/ # OpenAPI 3 + SPA embebida (//go:embed all:static/public/*)
│   │   │   ├── ws/                     # Hub WebSocket Melody (/api/v1/ws/events)
│   │   │   ├── cli/                    # Subcomando offline reset-password
│   │   │   └── worker/                 # Consumidores PubSub (thumbnails, collection_export/import) + scheduler
│   │   └── outbound/
│   │       ├── persistence/
│   │       │   ├── ent/schema/         # 19 esquemas Ent + mixins + gen/ (auto-generado)
│   │       │   ├── ent/repo/           # 14 adaptadores Repository + UnitOfWork transaccional
│   │       │   └── migrations/{sqlite3,postgres}/ # Migraciones Goose duales sincronizadas
│   │       ├── search/                 # DatabaseSearchAdapter + MeilisearchAdapter (debounce 2s + TLS policy)
│   │       ├── storage/                # GoCloudBlobAdapter (file, s3, gs, azblob, mem) + BLAKE3
│   │       ├── pubsub/                 # GoCloudPubSubAdapter (mem, sqs, nats, kafka, rabbit)
│   │       ├── security/               # Argon2id/HMAC hasher, OIDC PKCE provider, SSRF publicOnlyDialer & RedirectGuard, SVG sanitizer
│   │       ├── ai/                     # GeminiAdapter (Search Grounding) + CloudVisionAdapter (WEB_DETECTION)
│   │       ├── barcode/                # Multi-source EAN/UPC aggregator
│   │       ├── notify/                 # Shoutrrr SSRF-hardened + SMTP mailer
│   │       ├── labelmaker/             # Render Fabric.js -> PNG/PDF (fpdf), 7 formatos barras, CLI exec tokenizado
│   │       └── reporting/              # CSV import/export (formula-safe), BOM CSV, ZIP backup/restore (anti Zip Slip)
│   └── infrastructure/                 # CAPA 4: Cross-cutting wiring
│       ├── config/                     # ardanlabs/conf (BRAVOHOME_*), .env, _FILE secrets, MarshalJSON redaction
│       ├── otel/                       # OpenTelemetry traces/metrics/logs + frontend proxy + zerolog bridge
│       ├── sqlite/                     # Driver CGO-free modernc con PRAGMA foreign_keys y bh_fold
│       └── audit/                      # SecurityAuditLogger estructurado (JSON/OTel)
```

### 4.2 Seguridad, Middleware y Contratos de Error
- **Orden de extracción de token (`mwAuthToken`)**:
  1. Cookie HttpOnly `bh.auth.token` (requiere cookie `bh.auth.remember`).
  2. Header `Authorization: Bearer <token>`.
  3. Header `Sec-WebSocket-Protocol` segundo elemento con subprotocolo `"bh-auth"`.
  4. Query `?access_token=<token>` — **restringido**: solo acepta tokens de rol `attachments`, salvo en `/v1/ws/events` (`mwAllowQuerySessionToken`). **Las API Keys `bh_` solo se aceptan por header `Authorization: Bearer`.**
- **Cadenas de middleware**:
  - `userMW`: `mwAuthToken` → `mwTenant` → `mwRoles(OR, "user")`.
  - `ownerMW`: `userMW` → `mwGroupOwner` (`user_groups.role == "owner"`).
  - `assetMW`: `mwAuthToken` → `mwTenant` → `mwRoles(OR, "user", "attachments")`.
- **Rate Limiters**:
  - `authLimiter` (por `IP|path`, basado en fallos: 5 intentos / 1m, backoff exponencial 10s → 5m): `/users/login`, `/users/forgot-password`, `/users/reset-password`, `/users/login/oidc*`.
  - `registerLimiter` (5 req/min por IP): `/users/register`.
  - `notifierTestLimiter` (10 req/min por IP): `/notifiers/test`.
- **Cabeceras de Seguridad (`mid.SecurityHeaders`)**: `Cross-Origin-Embedder-Policy: require-corp`, `Cross-Origin-Opener-Policy: same-origin`, `Cross-Origin-Resource-Policy: same-site`, `Referrer-Policy: no-referrer`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `X-Permitted-Cross-Domain-Policies: none`, `Permissions-Policy` estricta.
- **Límite de Tamaño por Ruta**: `MaxUploadSize + 1 MB` (default 11 MB) global; `MaxImportSize + 1 MB` (default 1025 MB) en `POST /api/v1/group/import`.
- **Formato de Error Uniforme**: `{ "error": "mensaje", "fields"?: { "campo": "motivo" } }` (HTTP 400/401/403/404/409/413/422/429 con `Retry-After`/500/503).
- **Guardia SSRF Global (`internal/adapters/outbound/security`)**:
  - `InstallNotifierRedirectGuard` en el cliente HTTP dedicado para Shoutrrr: bloquea loopback (`BlockLocalhost=true`), bogons (`BlockBogonNets=true`), metadatos cloud (`BlockCloudMetadata=true`), soporta `AllowNets`/`BlockNets` y extrae IPv4 embebida de prefijos DNS64/NAT64 (`64:ff9b::/96`, `64:ff9b:1::/48`).
  - `publicOnlyDialer` en los adaptadores de IA (`GeminiVisionAdapter` y `bravohome-ai`): rechaza cualquier IP no pública antes de descargar fotos sugeridas por Gemini.
  - `MeilisearchConf.Validate()`: obliga a `https` si el host no es loopback ni red privada RFC1918/RFC4193.

### 4.3 Catálogo Completo de Endpoints (`/api/v1/...`)

#### A. Sistema, Tiempo Real y Documentación
- `GET /swagger/doc.json` y `GET /swagger/*` — Especificación OpenAPI dinámica y UI.
- `/*` (fallback) — Sirve SPA embebida (`static/public/*`, fallback a `index.html`).
- `GET /api/v1/status` *(Public)* — `APISummary` (`title: "BravoHome"`, `build`, `latest`, `demo`, `allowRegistration`, `labelPrinting`, `oidc:{enabled,buttonText,autoRedirect,allowLocal}`, `telemetry:{enabled}`).
- `GET /api/v1/currencies` *(Public, Cache 600s)* — Lista de monedas ISO 4217.
- `GET /api/v1/ws/events` *(`userMW` + `mwAllowQuerySessionToken`)* — WebSocket Melody; emite `{"event":"<topic>"}` por grupo y `{"event":"ping"}` cada 10s.
- `POST /api/v1/telemetry` *(`userMW`, si OTel + Proxy activos)* — Proxy OTLP del navegador al collector.

#### B. Autenticación, Usuarios y API Keys
- `POST /api/v1/users/register` *(Public + `registerLimiter`)* — `{token?, name, email, password(min=12, max=128, NIST 800-63B)}` → `204`.
- `POST /api/v1/users/login` *(Public + `authLimiter`)* — `?provider=local`, `{username, password, stayLoggedIn}` → `200 {token, expiresAt, attachmentToken}` + cookies.
- `POST /api/v1/users/forgot-password` *(Public + `authLimiter`)* — `{email}` → `204` siempre (envío SMTP asíncrono; 403 en demo).
- `POST /api/v1/users/reset-password` *(Public + `authLimiter`)* — `{token(min=20), password(min=12, max=128, NIST 800-63B)}` → `204` (atómico, revoca todas las sesiones).
- `GET /api/v1/users/login/oidc` y `GET /api/v1/users/login/oidc/callback` *(Public + `authLimiter`, si OIDC activo)* — Flujo OIDC PKCE S256.
- `POST /api/v1/users/logout` *(`userMW`)* → `204` (400 si API key).
- `POST /api/v1/users/logout/all` *(`userMW`)* → `204` (revoca todas las sesiones, conserva API keys).
- `GET /api/v1/users/refresh` *(`userMW`)* → `200` rota token de sesión.
- `GET/PUT/DELETE /api/v1/users/self` *(`userMW`)* — Perfil del usuario (`DELETE` bloqueado en demo).
- `GET/PUT /api/v1/users/self/settings` *(`userMW`)* — JSON de preferencias sincronizadas (máx 64 KiB, `Cache-Control: no-store`, publica `user.mutation`).
- `PUT /api/v1/users/self/change-password` *(`userMW`)* — `{current, new}` → `204` (revoca otras sesiones).
- `GET/POST /api/v1/users/self/api-keys` y `DELETE /api/v1/users/self/api-keys/{id}` *(`userMW`)* — `POST` devuelve `token: "bh_..."` una única vez (TTL default 30d).

#### C. Grupos (Colecciones), Miembros, Invitaciones, Backups ZIP y Estadísticas
- `GET /api/v1/groups/all` *(`userMW`)* — Todas las colecciones del usuario.
- `POST /api/v1/groups` *(`userMW`)* — Crea colección (usuario como `owner` + entity types base).
- `GET /api/v1/groups` *(`userMW`)*, `PUT/DELETE /api/v1/groups` *(`ownerMW`)* — Ver, editar moneda/nombre, eliminar (protege último grupo y reasigna miembros huérfanos en TX).
- `GET /api/v1/groups/members` *(`userMW`)*, `DELETE /api/v1/groups/members/{user_id}` *(`ownerMW`)* — Gestión de miembros.
- `GET /api/v1/groups/invitations` *(`userMW`)*, `POST /api/v1/groups/invitations` *(`ownerMW`, `uses: 1..100`)*, `DELETE /api/v1/groups/invitations/{id}` *(`ownerMW`)*, `POST /api/v1/groups/invitations/{token}` *(`userMW`, acepta invitación)*.
- `POST /api/v1/group/exports` → `202 ExportOut`, `GET /api/v1/group/exports`, `GET /api/v1/group/exports/{id}`, `GET /api/v1/group/exports/{id}/download` (`application/zip`), `DELETE /api/v1/group/exports/{id}` *(`userMW`)*.
- `POST /api/v1/group/import` *(`userMW`, valida owner en handler, multipart `file` .zip ≤ `MaxImportSize`)* → `202 ExportOut` (409 si la colección ya tiene datos de usuario; restaura 10 tablas en orden topológico con remapeo de UUIDs y parcheo de FKs circulares en 2ª pasada).
- `GET /api/v1/groups/statistics` — Totales de usuarios, ítems, ubicaciones, tags, valor total y con garantía.
- `GET /api/v1/groups/statistics/purchase-price?start=&end=` — Serie `ValueOverTime`.
- `GET /api/v1/groups/statistics/locations` y `/tags` — Totales agregados por organizador.

#### D. Entidades Unificadas (Items & Locations), Árbol, CSV, Adjuntos y Assets
- `GET /api/v1/entities` *(`userMW`)* — Filtros: `q` (`#123` busca `asset_id`), `page`, `pageSize`, `tags[]`, `matchAllTags`, `negateTags`, `parentIds[]`, `entityTypeIds[]`, `isLocation`, `filterChildren`, `onlyWithPhoto`, `onlyWithoutPhoto`, `includeArchived`, `fields[]` (`clave=valor`), `orderBy` (`name|createdAt|updatedAt|assetId`), `orderDirection` (`asc|desc`). Devuelve `EntityListResult` con `totalPrice` (excluyendo vendidos).
- `POST /api/v1/entities` *(`userMW`)* — `EntityCreate` (incluye `purchasePrice`, `purchaseFrom`, `modelNumber`, `manufacturer`, `icon`, `locationId`, `tagIds`).
- `GET/PUT/PATCH/DELETE /api/v1/entities/{id}` *(`userMW`)*.
- `POST /api/v1/entities/{id}/duplicate` *(`userMW`)* — `{copyMaintenance, copyAttachments, copyCustomFields, copyPrefix}`.
- `GET /api/v1/entities/{id}/path` *(`userMW`)* — Breadcrumb desde la raíz.
- `GET /api/v1/entities/tree?withItems=bool` *(`userMW`)* — CTE recursivo respetando overrides de ubicación.
- `GET /api/v1/entities/fields` y `GET /api/v1/entities/fields/values?field=<name>` *(`userMW`)*.
- `POST /api/v1/entities/import` *(`userMW`, multipart `csv`)* — Importación CSV `BH.*`: crea tags y ubicaciones jerárquicas (soporta `/` en nombres con separador interno `\x1f`), reconstruye filas de ubicaciones detectando `/location/` en `BH.url`, actualiza por `import_ref` sin alterar `asset_id`, y enlaza `parent_import_ref` en 2ª pasada.
- `GET /api/v1/entities/export` *(`userMW`)* — `text/csv` con neutralización contra *CSV formula injection* (`=`, `+`, `-`, `@`, `\t`, `\r`).
- `GET /api/v1/assets/{id}` *(`userMW`)* — Resuelve Asset ID (`000-001` o `1`).
- `POST /api/v1/entities/{id}/attachments` *(`userMW`, multipart `file`, `name`, `type`, `primary`)* — Hash BLAKE3, almacenamiento en `<gid>/documents/<hash>`, encola thumbnail en PubSub si es imagen.
- `POST /api/v1/entities/{id}/attachments/external` *(`userMW`)* — Guarda enlace externo (`mime_type="link/url"`).
- `GET /api/v1/entities/{id}/attachments/{attachment_id}` *(`assetMW`)* — `inline` solo para imágenes/PDF seguros (bloquea SVG/HTML/JS inline con CSP sandbox), `302` si es enlace externo.
- `PUT/DELETE /api/v1/entities/{id}/attachments/{attachment_id}` *(`userMW`)*.

#### E. Entity Types, Tags, Plantillas y Mantenimiento
- `GET/POST /api/v1/entity-types`, `PUT/DELETE /api/v1/entity-types/{id}` *(`userMW`)*.
- `GET/POST /api/v1/tags`, `GET/PUT/DELETE /api/v1/tags/{id}` *(`userMW`)*.
- `GET/POST /api/v1/templates`, `GET/PUT/DELETE /api/v1/templates/{id}`, `POST /api/v1/templates/{id}/create-item` *(`userMW`)*.
- `GET/POST /api/v1/entities/{id}/maintenance?status=scheduled|completed|both`, `GET /api/v1/maintenance`, `PUT/DELETE /api/v1/maintenance/{id}` *(`userMW`)*.

#### F. Plantillas de Etiquetas, Labelmaker y QR
- `GET/POST /api/v1/label-templates`, `GET/PUT/DELETE /api/v1/label-templates/{id}`, `POST /api/v1/label-templates/{id}/duplicate` *(`userMW`)*.
- `GET /api/v1/label-templates/presets` (Avery, Brother, Dymo, Brady, Zebra) y `GET /api/v1/label-templates/barcode-formats` (`qr`, `code128`, `code39`, `datamatrix`, `ean13`, `ean8`, `upca`).
- `GET /api/v1/label-templates/{id}/preview` (`image/png`), `POST .../render` (hasta 500 ítems, `png|pdf`, `Letter|A4|Custom`, `showCutGuides`, `skipLabels`), `POST .../render-locations`, `POST .../render-assets` (rango hasta 1000 Asset IDs).
- `POST /api/v1/label-templates/{id}/print` y `POST .../print-locations` (ejecuta `BRAVOHOME_LABEL_MAKER_PRINT_COMMAND` con argumentos tokenizados, timeout 60s, máx 100 copias/ítem, 500 total).
- Etiquetas rápidas y QR: `GET /api/v1/labelmaker/{entity|item|location|asset}/{id}?print=bool` y `GET /api/v1/qrcode?data=...` *(`assetMW`, JPEG con logo embebido)*.

#### G. Notifiers, Acciones de Mantenimiento, Reportes, Código de Barras, IA Integrada e Iconos Personalizados
- `GET/POST /api/v1/notifiers`, `PUT/DELETE /api/v1/notifiers/{id}`, `POST /api/v1/notifiers/test` *(`userMW` + `notifierTestLimiter`, envía `"Test message from BravoHome"`).*
- Acciones (`POST /api/v1/actions/*`): `ensure-asset-ids`, `zero-item-time-fields`, `ensure-import-refs`, `set-primary-photos`, `create-missing-thumbnails`, `wipe-inventory` *(owner, bloqueado en demo, opciones `wipeTags`, `wipeLocations`, `wipeMaintenance`)*.
- `GET /api/v1/reporting/bill-of-materials` — CSV de lista de materiales valorada.
- `GET /api/v1/products/search-from-barcode?productEAN=...` — Consulta concurrente a `upcitemdb.com`, `barcodespider.com` (si hay token), `openfoodfacts.org`, `openbeautyfacts.org`, `openproductsfacts.org`; descarga imagen HTTPS en base64.
- **`POST /api/v1/products/ai-lookup`** — Request `{prompt(1..2000), currency, existingTags(max 500), language}` → Gemini `generateContent` con `tools: [{"google_search": {}}]`, `temperature: 0.2`, timeout configurable (default 180s). Descarga foto con `publicOnlyDialer` (SSRF-safe): intenta `imageUrls` directos y fallback `og:image`/`twitter:image`/Amazon `landingImage`. Responde `503` si `BRAVOHOME_AI_GEMINI_API_KEY` está vacía.
- **`POST /api/v1/products/picture-lookup`** — Request `{image(dataURI/base64 <=8MB), currency, existingTags, language}`. Usa `BRAVOHOME_AI_VISION_API_KEY` (fallback `BRAVOHOME_AI_GEMINI_API_KEY`) contra `https://vision.googleapis.com/v1/images:annotate` (`WEB_DETECTION`). Extrae `bestGuess`, hasta 8 `entities` y 5 `pages`; luego enriquece vía Gemini + Google Search. Responde `422` si Vision no identifica nada, o devuelve `warning` si Vision funcionó pero Gemini falló.
- **`POST /api/v1/location-icons`** — Request `{iconify?: "prefix:name", data?: "data:...;base64,..."}`. Si es `iconify`, descarga SVG de `https://api.iconify.design/{prefix}/{name}.svg` (máx 256 KiB) y sanitiza XSS/scripts/enlaces externos; si es `data`, valida SVG/PNG/JPEG/WebP/GIF (máx 1 MiB). Almacena por hash contenido en `<gid>/icons/<sha256>.<ext>` y devuelve `{icon: "custom:<sha256>.<ext>"}`.
- **`GET /api/v1/location-icons/{file}`** *(`assetMW`)* — Valida regex `^[a-f0-9]{64}\.(svg|png|jpg|webp|gif)$`, devuelve con `Cache-Control: private, max-age=31536000, immutable` y CSP sandbox.

### 4.4 Tareas Recurrentes, Workers PubSub y CLI Offline
- **Tareas Recurrentes**:
  - `purge-tokens`, `purge-password-reset-tokens`, `purge-invitations`, `purge-stale-exports` (>7 días): cada **24h**.
  - `send-notifications`: evalúa cada **1h**; cuando la hora local es **08:00**, notifica `MaintenanceEntry` programados para hoy (sin completar) vía `Notifier`s activos.
  - `get-latest-github-release`: cada **1h** (si `GithubReleaseCheck=true`).
  - `send-analytics`: diario a medianoche UTC (si `AllowAnalytics=true`).
  - `seed_database`: al inicio si `BRAVOHOME_DEMO=true` (crea `demo@example.com` / `BRAVOHOME_DEMO_PASSWORD` e importa 6 ítems Z-Wave de ejemplo).
- **Workers PubSub**:
  - `thumbnails`: decodifica JPEG/PNG/GIF/BMP/TIFF/WebP/AVIF/HEIC/JXL (límite 100 MB, 10,000 px), aplica orientación EXIF, redimensiona a `500x500` por defecto y enlaza `Attachment(type="thumbnail")`.
  - `collection_export` / `collection_import`: empaqueta/restaura las 10 tablas de grupo + `manifest.json` (`schemaVersion: 1`) + blobs.
- **CLI Offline**: `bravohome reset-password --email=<addr>` ejecuta migraciones, genera token de 1h y muestra la URL de restablecimiento.

---

## 5. Especificación Exhaustiva del Frontend SPA (Nuxt 4 + Vue 3)

### 5.1 Configuración Nuxt, Clean Architecture Frontend y Convenciones
- **Separación por capas en `frontend/`**:
  - `domain/`: modelos tipados, validadores puros (contraseñas, ciclos de tags, formato `AssetID`, parseo de fechas `dateOnly`, homografía matemática `solveHomography`), sin dependencias de Vue ni `fetch`.
  - `application/`: 3 Pinia stores (`stores/`) + composables de casos de uso (`use-collections`, `use-view-preferences-sync`, `use-barcode-detector`, `use-label-templates`).
  - `adapters/`: clientes API HTTP tipados (`adapters/api/classes/*.ts` + `types/data-contracts.ts`), cliente WebSocket (`use-server-events`), driver BLE (`use-supvan-printer`), Web Worker (`workers/barcode-detector.ts`) y cliente OTel (`plugins/otel.client.ts`).
  - `ui/`: `pages/`, `layouts/`, `components/` (solo presentación e interacción; nunca invocan `fetch` directo ni manipulan tokens).
- `ssr: false`, `components: { dirs: [] }` (todos los `.vue` se importan explícitamente; los `composables/` sí se auto-importan).
- Dev proxy Nitro: `/api` → `http://localhost:7745/api` con `ws: true` y `changeOrigin: false` (para conservar cookies en LAN).
- PWA Manifest: `name: "BravoHome"`, `start_url: "/home"`, `theme_color: "#1B365D"`, estrategia Workbox `NetworkFirst` para `GET /api` (TTL 24h) excluyendo `/api` del `navigateFallback`.
- Blocking `<script src="/set-theme.js">` en `<head>` lee `localStorage["bravohome/preferences/location"].theme` antes del montaje para evitar FOUC.

### 5.2 Mapa Completo de Rutas (32 Páginas) y Layouts
- **Layouts**:
  - `layouts/empty.vue`: `<Toaster />` + `<slot />` (`/`, `/forgot-password`, `/reset-password`, `/scanner-ar`).
  - `layouts/default.vue`: Shell autenticado bajo estética **Apple Liquid Glass** sobre fondo dinámico *mesh-gradient* difuminado: **dock de navegación flotante en píldora (`9999px`)** desacoplado en la parte **inferior en móvil** (con cápsula interna iluminada en la pestaña activa y hoja `Sheet` para acciones secundarias) y **barra/rail flotante superior-izquierdo en escritorio** (`SidebarProvider`), cabecera flotante de cristal con búsqueda rápida, botón escáner y **toggle instantáneo Light Glass / Dark Glass**, gestor de auto-join `?token=...`, suscripción WebSocket global y 12 modales globales montados.
- **Middleware `auth`**: verifica cookie `bh.auth.session === "true"`, guarda ruta de retorno en `useState("authRedirect")`, hidrata `user.self()` y redirige a `/` si falla.
- **Rutas**:
  - **Auth**: `/` (Login, Registro, Invitación `?token=`, OIDC + `autoRedirect` + `?oidc_error=`, Demo), `/forgot-password`, `/reset-password`, `/no-collections`.
  - **Dashboard y Búsqueda**: `/home` (4 KPI `StatCard`, últimos 5 ítems con columnas fijas, grid de ubicaciones raíz, nube de tags), `/items` (308 → `/search`), `/search` (14 query params sincronizados en URL, `#assetId`, filtro dinámico de campos personalizados, búsquedas guardadas).
  - **Entidades**: `/item/:id` (tabs `Details`, `/edit`, `/maintenance`; stepper `+/-` cantidad, impresión LabelTemplate + Supvan BLE, QR, sub-ítems, duplicar con Shift para opciones temporales, guardar como plantilla, adjuntos categorizados en 5 tipos), `/locations` (árbol jerárquico expandible con estado hash de 8 chars en URL y toggle `showItems`), `/location/:id` (galería, `LocationIcon`, breadcrumbs, ítems contenidos, sub-ubicaciones) y `/location/:id/edit` (incluye `LocationIconPicker` y conversión Item↔Location).
  - **Organización**: `/tags`, `/tag/:id` (creación/edición con color WCAG + icono + prevención de ciclos), `/label/:id` (308 → `/tag/:id`), `/a/:id` (301 → `/assets/:id`), `/assets/:id` (0→`/home`, 1→`/item/:id`, N→grid desambiguación).
  - **Plantillas, Mantenimiento y Escáner**: `/templates`, `/template/:id`, `/maintenance`, `/scanner-ar`.
  - **Etiquetas y Reportes**: `/label-templates` (galería + import JSON ≤4MB), `/label-templates/:id/edit` (Editor Fabric.js), `/label-templates/batch` (impresión por lotes con drag-to-reorder y copias 1–100), `/reports/label-generator` (rangos Asset ID 1–1000 en PDF).
  - **Perfil**: `/profile` (perfil, contraseña, cerrar todas las sesiones, ajustes por defecto de duplicado, idioma y `overrideFormatLocale`, API Keys, **Configuración Impresora BLE Supvan**, selector de 31 temas, eliminar cuenta).
  - **Colección (`/collection/*`)**: `/members`, `/invites`, `/notifiers` (con botón Test), `/settings` (nombre + moneda), `/entity-types` (`isLocation` + `defaultTemplateId`), `/tools` (Reportes, CSV Import/Export, Backups/Restore ZIP con progreso WS, Acciones de mantenimiento, Danger Zone *Wipe Inventory*).

### 5.3 Stores Pinia, Composables y DialogProvider
- **3 Pinia Stores**: `useLocationStore` (`parents`, `Locations`, `tree` con deduplicación de promesas), `useTagStore` (`allTags`, `getAncestors`, `withAncestors`), `useEntityTypeStore` (`allTypes`, `locationTypes`, `itemTypes`).
- **`DialogProvider`**: Contexto tipado con **31 `DialogID`s**, mapas de parámetros y resultados en compilación, y `useDialogHotkey` (incluye Command Palette en `Ctrl+\`` con atajos `1`/`2`/`3` y creación directa `Shift+1/2/3`).
- **`useUserApi()`**: Inyecta `X-Tenant: preferences.collectionId`, registra interceptores globales **401** (invalida sesión → `/`) y **403** (limpia `collectionId`), y expone 16 clases cliente (`tags`, `items`, `templates`, `entityTypes`, `labelTemplates`, `maintenance`, `group`, `user`, `actions`, `stats`, `assets`, `reports`, `notifiers`, `products`, `locationIcons`, `backups`).
- **`useViewPreferencesSync()`**: Persiste en `localStorage["bravohome/preferences/location"]` y sincroniza bidireccionalmente con `/v1/users/self/settings` con debounce de 400ms, control de revisión, **3-way merge campo a campo** ante ediciones concurrentes, reintento a 1s y recarga por evento WS `user.mutation` (excluyendo `itemDisplayView` y `shownMultiTabWarning`).
- **`useServerEvents()`**: Singleton WS a `/api/v1/ws/events?tenant=<id>` con subprotocolo `["bh-auth", attachmentToken]`, reconexión exponencial 1s→30s y throttle 500–1000ms.

### 5.4 Módulos Interactivos Avanzados
1. **Modal de Creación de Entidades (`Entity/CreateModal.vue`)**:
   - Barra de acciones superior: **Picture to AI** (`capture="environment"` → `PictureLookupPanel.vue`), **Get info with AI** (`AILookupPanel.vue`), **Aplicar Plantilla**, **Escanear Código**, **Introducir Código de Barras** (`Item/BarcodeModal.vue`).
   - Subida múltiple de fotos (`PhotoUploader.vue`) con rotación cliente, borrado y selección de foto principal; botones *"Crear"* y *"Crear y añadir otro"*.
2. **Vistas Card / TanStack Table y Acciones Masivas**:
   - Columnas reordenables y ocultables (persistidas en preferencias) + soporte `fixedColumns` (usado en `/home`), paginación `12/24/48/96`, filas expandibles.
   - Acciones masivas: cambiar ubicación, añadir/quitar tags (intersección/unión, ejecutadas **secuencialmente** para evitar bloqueos de escritura SQLite), crear mantenimiento masivo, duplicar, imprimir etiquetas, eliminar y exportar selección a CSV/JSON (solo columnas visibles).
3. **Editor Visual de Etiquetas (`LabelTemplate/Editor/Canvas.vue`, Fabric.js v7)**:
   - Unidades `mm` / `in` (auto-detectadas por región en `useMeasurement`) convertidas a 96 DPI en pantalla; zoom `25%–400%`, reglas, grid y snap (5–50px), borde configurable, historial Undo/Redo de **50 pasos**, `Ctrl/Cmd+S`.
   - Elementos: **Texto / Text Frame** (fuente 6–72, negrita, alineación, color, Word Wrap, **Autofit por búsqueda binaria** y 17 placeholders `{{name}}`, `{{description}}`, `{{asset_id}}`, `{{serial_number}}`, `{{model_number}}`, `{{manufacturer}}`, `{{location}}`, `{{location_path}}`, `{{tags}}`, `{{quantity}}`, `{{item_count}}`, `{{notes}}`, `{{item_url}}`, `{{location_url}}`, `{{asset_url}}`, `{{current_date}}`, `{{current_time}}`), **Códigos de Barras / QR** (con aviso de densidad si `dotsPerModule < 2`), **Rectángulo / Línea**, e **Imágenes** (PNG/JPEG/GIF ≤ 512 KB como data URL).
   - Preview en vivo del servidor con debounce 500ms contra cualquier ítem real + panel de hoja (`SheetLayoutPanel`) con márgenes, gutters y offsets X/Y de calibración.
4. **Escáner Modal (`@zxing/library`) + Escáner AR (`pages/scanner-ar.vue`, `workers/barcode-detector.ts`)**:
   - Modal: selector de cámara persistido en `bravohome:lastUsedDeviceId`, navega URLs internas o abre búsqueda de producto para `EAN_13`/`UPC_A`/`UPC_E`.
   - AR: Web Worker con `BarcodeDetector({ formats: ["qr_code"] })` a ~20fps (`50ms`), caché de entidades 60s, suavizado LERP `0.6`, cálculo de **homografía proyectiva de 4 puntos (`solveHomography` → `homographyToMatrix3d`)** aplicada con CSS `matrix3d(...)` para proyectar la ficha flotante en perspectiva real bajo cada QR (máx 10 simultáneos, expulsión a 1.5s).
5. **Iconos Glass de Ubicación (`Location/Icon.vue`, `IconPicker.vue`, `locationIcons.ts`, `locationIconMatch.ts`)**:
   - 50+ iconos MDI sobre mosaicos traslúcidos con gradiente de 2 paradas (`.glass-icon`), motor de **auto-asignación por palabras clave multilingüe** según el nombre de la ubicación, buscador live en `api.iconify.design/search` (filtro solo color) y subida directa (`custom:<sha256>.<ext>`).
6. **Impresora Térmica Bluetooth Supvan T50M Pro (`composables/use-supvan-printer.ts`)**:
   - Web Bluetooth API GATT: Servicio `00010203-0405-0607-0809-0a0b0c0d1910`, Write `...2b10`, Notify `...2b11`, MTU `512` bytes.
   - Especificación hardware: **203 DPI**, cabezal de **384 dots (48 mm)**, anchos de cinta `6, 9, 12, 15, 20, 24, 30, 40, 50 mm`, altura `0` (automática proporcional) o fija en mm, densidad `1..5` (default `3`), `autoCut` booleano.
   - Protocolo de tramas: `[0x7E, 0x5A, cmdId, lenLo, lenHi, ...payload, xorChecksum]`. Comandos: `0x01` (Status/Batería/Cinta), `0x04` (Print Start), `0x05` (Print Data RLE `[count(1..255), byte]`), `0x06` (Print End), `0x09` (Set Density).
7. **Temas BravoHome Glass e i18n**:
   - 31 temas HSL en `lib/data/themes.ts` y `assets/css/main.css` (utilidades `.glass`, `.glass-thin`, `.glass-tint`, `.glass-selected`, `.glass-press`, `.glass-icon`); por defecto `bravohome` (*Light Glass*) y `glassdark` (*Dark Glass*) con selector rápido accesible en la interfaz y en `/profile`.
   - 44 locales JSON en `locales/` usando `vue-i18n` + `IntlMessageFormat` (ICU).

### 5.5 Sistema de Diseño UI/UX: Apple Liquid Glass (iOS 26 / macOS Tahoe)

Actúa como un **Senior Apple UI/UX Engineer** al diseñar cada vista, tarjeta, modal y control de **BravoHome** (inventario doméstico/profesional, dashboard de KPIs, explorador de ubicaciones y editor visual) aplicando estrictamente el lenguaje visual **Apple Liquid Glass (iOS 26 / macOS Tahoe)** sobre **Nuxt 4 + Vue 3 + Tailwind CSS + shadcn-vue/Reka UI**:

- **Reglas Materiales y Ópticas Fundamentales**:
  1. **Capas Translúcidas (*Translucent Layering*)**: Usa contenedores flotantes de cristal multicapa con `backdrop-filter: blur(24px) saturate(180%)` sobre un fondo dinámico, rico y suavemente difuminado tipo **mesh-gradient** (adaptado a Light Glass y Dark Glass) para que los colores se filtren de forma orgánica a través de la UI.
  2. **Brillos Especulares y Bordes (*Specular Highlights & Borders*)**: Toda tarjeta de cristal y botón en píldora debe incluir un resaltado interior direccional ultrafino (`1px`) en los bordes **superior e izquierdo** (`rgba(255, 255, 255, 0.35)`) que se desvanece hacia un contorno sutilmente más oscuro (`rgba(255, 255, 255, 0.08)`), simulando grosor óptico de vidrio curvo y refractivo.
  3. **Profundidad Líquida y Elevación (*Liquid Depth & Elevation*)**: Separa los controles en primer plano de los paneles de fondo usando **translucidez escalonada** (mayor opacidad y bordes especulares más luminosos en controles activos y modales) acompañada de sombras ambientales suaves y difusas (`0 20px 40px rgba(0, 0, 0, 0.15)`), **nunca sombras duras ni opacas**.

- **Geometría, Layout y Tipografía**:
  1. **Geometría (*Squircle & Pill*)**: Aplica esquinas continuas tipo *squircle* (`border-radius: 24px` a `32px` en tarjetas, paneles y modales; `border-radius: 9999px` en barras de pestañas flotantes, cápsulas activas, chips y botones píldora) con márgenes exteriores generosos para que los paneles luzcan suspendidos en el espacio.
  2. **Navegación Flotante (*Floating Navigation*)**: Ubica la navegación principal en un **dock flotante de cristal en forma de píldora**, desacoplado de los bordes de la pantalla: en la **parte inferior en móvil** y en la **parte superior o izquierda en escritorio**, resaltando o transformando dinámicamente la pestaña activa con una **cápsula interna de cristal iluminada**.
  3. **Tipografía y Contraste**: Emplea tipografía *system sans-serif* limpia (`-apple-system, BlinkMacSystemFont, "SF Pro Display", "SF Pro Text", sans-serif`), *tracking* ajustado (`letter-spacing: -0.02em` a `-0.03em`) en encabezados, y texto primario de alto contraste (**`#FFFFFF`** sobre Dark Glass / **`#111111`** sobre Light Glass) con mezcla sutil de vibrancia (*vibrancy blending*) en etiquetas y metadatos secundarios.

- **Micro-interacciones con Física de Resorte (*Spring-Physics*)**:
  - Todas las transiciones interactivas (hover, tap, cambio de cápsula activa, apertura de modales/drawers y conmutación de tema) usan curvas de resorte fluidas (`transition: transform 280ms cubic-bezier(0.22, 1, 0.36, 1), box-shadow 280ms cubic-bezier(0.22, 1, 0.36, 1)`).
  - En `:hover` / interacción activa, los botones y tarjetas interactivas escalan sutilmente (`transform: scale(1.02)`) e intensifican el resplandor especular de su borde superior (con respuesta táctil `scale(0.98)` en `:active` y respeto obligatorio a `@media (prefers-reduced-motion: reduce)`).

- **Entregable Visual Responsivo y Toggle Light/Dark Glass**:
  - Construye todos los componentes responsivos en **Nuxt 4 + Vue 3 + Tailwind CSS** con datos de muestra realistas en modo demo (`BRAVOHOME_DEMO=true`: KPIs de inventario, ubicaciones con iconos de cristal, artículos valorados, garantías y mantenimientos) y un **conmutador directo de un clic entre Light Glass (`bravohome`) y Dark Glass (`glassdark`)** accesible tanto en la barra flotante como en `/profile`, sincronizado sin parpadeo FOUC mediante `/set-theme.js` y `useViewPreferencesSync()`.

- **Referencia de Tokens CSS Base (`assets/css/main.css`)**:
  ```css
  .liquid-glass-surface {
    backdrop-filter: blur(24px) saturate(180%);
    -webkit-backdrop-filter: blur(24px) saturate(180%);
    border-radius: 28px;
    border: 1px solid rgba(255, 255, 255, 0.08);
    box-shadow:
      inset 1px 1px 0 rgba(255, 255, 255, 0.35),
      inset -1px -1px 0 rgba(255, 255, 255, 0.08),
      0 20px 40px rgba(0, 0, 0, 0.15);
  }
  .liquid-glass-pill {
    border-radius: 9999px;
    transition: transform 280ms cubic-bezier(0.22, 1, 0.36, 1),
                box-shadow 280ms cubic-bezier(0.22, 1, 0.36, 1);
  }
  .liquid-glass-pill:hover {
    transform: scale(1.02);
    box-shadow:
      inset 1px 1px 0 rgba(255, 255, 255, 0.55),
      0 20px 40px rgba(0, 0, 0, 0.18);
  }
  ```

---

## 6. Especificación del Sidecar Opcional `bravohome-ai/`

Microservicio proxy opcional diseñado para entornos donde se desea desacoplar la lógica y claves de IA del contenedor principal de BravoHome:

### 6.1 `server.js` (Node 22, 0 dependencias)
- **Proxy HTTP + WebSocket**:
  - Reenvía todo tráfico a `BRAVOHOME_URL` (default `http://bravohome:7745`), reescribiendo `Host` y **eliminando `accept-encoding`** para recibir HTML sin comprimir.
  - Respuestas no-HTML se transmiten en streaming; respuestas `text/html` se acumulan en UTF-8, inyectan `<script src="/__ai/inject.js" defer></script>` antes de `</head>`, eliminan `content-encoding`/`etag` y recalculan `content-length`.
  - En evento `upgrade`, abre socket TCP crudo (`net.connect`) y puentea bidireccionalmente las tramas WebSocket.
- **Endpoints propios**:
  - `GET /__ai/inject.js` (`Cache-Control: no-cache`, servido desde buffer en memoria).
  - `GET /__ai/health` → `{ ok: true, model, keySet }`.
  - `POST /__ai/fill` (cuerpo máx 100 KB):
    1. Gate de autenticación: consulta `GET ${BRAVOHOME_URL}/api/v1/users/self` reenviando `cookie` y `authorization` (timeout 5s); devuelve `401` si no está autenticado.
    2. Llama a `https://generativelanguage.googleapis.com/v1beta/models/${GEMINI_MODEL}:generateContent` con header `x-goog-api-key`, `tools: [{ google_search: {} }]`, `temperature: 0.2`, timeout 120s.
    3. **Plantilla exacta del prompt enviado a Gemini**:
       ```text
       Today is ${today}. You help catalogue items in a home inventory app.
       The user describes an item: """${userPrompt}"""

       Use Google Search to identify the exact product and find what it costs NEW today in ${COUNTRY}, in ${CURRENCY}.
       Prefer ${PREFERRED_SHOP}; otherwise use another well-known shop selling in ${COUNTRY}. Use the price the shop shows today, not the launch price.
       Existing tags in the app: ${existingTags.length ? existingTags.join(', ') : '(none)'}.
       Reuse existing tags (exact spelling) when they fit; only invent short new ones when needed.

       Reply with ONLY one JSON object and nothing else:
       {
         "name": "short product name",
         "description": "1-3 sentences with the key specs, max 900 characters, in the same language as the user's description",
         "manufacturer": "brand",
         "modelNumber": "model / part number or empty string",
         "tags": ["at least 3, at most 6 tags"],
         "price": {"amount": 123.45, "currency": "${CURRENCY}", "store": "shop name", "url": "product page URL"},
         "imageUrls": ["up to 4 direct URLs to product photos (.jpg/.png/.webp), from the manufacturer or a shop"],
         "productPageUrls": ["up to 4 product page URLs"]
       }
       If you cannot find a price, set "price" to null.
       ```
    4. Obtiene imagen del producto (timeout 10s, tamaño `5 KB..8 MB`, rechaza SVG): prueba hasta 4 `imageUrls` directos y hace fallback extrayendo `<meta property/name="og:image|og:image:secure_url|twitter:image">` de hasta 8 páginas (`price.url`, `productPageUrls`, `groundingChunks`), devolviendo `{ dataUrl, source }`.

### 6.2 `inject.js` (IIFE Cliente)
- Usa `MutationObserver` sobre `document.documentElement` buscando `[role=dialog]` con `#photo-uploader` y `h2`.
- Inserta el botón **Get info with AI** en la barra de acciones de la cabecera y el panel colapsable `.bhai-panel` con estilos vinculados a las variables CSS de shadcn (`--border`, `--primary`, `--radius`, etc.).
- Obtiene tags de `GET /api/v1/tags`, llama a `POST /__ai/fill` y rellena:
  - Nombre y descripción usando el setter nativo del prototipo (`Object.getOwnPropertyDescriptor(..., 'value').set`) + eventos `input`/`change` para disparar la reactividad Vue.
  - Etiquetas secuencialmente sobre `input[role=combobox]` seleccionando coincidencia exacta o creando nueva etiqueta en `[role=option]`.
  - Foto convirtiendo `dataUrl` → `Blob` → `File` vía `DataTransfer` sobre `#photo-uploader`.
- **Backfill post-creación**: Al interceptar el submit (o *"Create and Add Another"*), hace polling hasta 30 veces (1s) a `GET /api/v1/entities?q=<name>&pageSize=50` comprobando `createdAt >= serverNow - 120s`, lee `GET /api/v1/entities/:id` y ejecuta `PUT /api/v1/entities/:id` para guardar `purchasePrice`, `purchaseFrom`, `manufacturer` y `modelNumber`, mostrando un toast de resultado. *(Nota de despliegue: cuando el backend principal ya tiene activadas las claves `BRAVOHOME_AI_*` integradas, no es necesario desplegar este sidecar delante de BravoHome para evitar duplicar el botón en el modal.)*

---

## 7. Configuración, Variables de Entorno y Despliegue

### 7.1 Variables de Entorno del Backend (`BRAVOHOME_*`)
Soporta carga desde `.env` (`BRAVOHOME_ENV_FILE`, default `./.env`) y archivos de secretos Docker/K8s mediante sufijo `BRAVOHOME_<NOMBRE>_FILE` (tienen precedencia sobre variables planas). Todos los secretos se redactan como `[REDACTED]` en `MarshalJSON`.

| Grupo | Variables Clave y Valores por Defecto |
|---|---|
| **General / Demo** | `BRAVOHOME_MODE` (`development`\|`production`), `BRAVOHOME_DEMO` (`false`), `BRAVOHOME_DEMO_PASSWORD` (`demodemo`), `BRAVOHOME_DEBUG_ENABLED` (`false`), `BRAVOHOME_DEBUG_PORT` (`4000`, solo `127.0.0.1`), `BRAVOHOME_LOG_LEVEL` (`info`), `BRAVOHOME_LOG_FORMAT` (`text`\|`json`) |
| **Web** | `BRAVOHOME_WEB_PORT` (`7745`), `BRAVOHOME_WEB_HOST` (`""` \| `unix://...` \| `sysd://...`), `BRAVOHOME_WEB_MAX_UPLOAD_SIZE` (`10` MB), `BRAVOHOME_WEB_MAX_IMPORT_SIZE` (`1024` MB), `BRAVOHOME_WEB_MAX_PARSE_MEMORY` (`64` MB), `BRAVOHOME_WEB_READ_TIMEOUT` (`10s`), `BRAVOHOME_WEB_WRITE_TIMEOUT` (`10s`), `BRAVOHOME_WEB_IDLE_TIMEOUT` (`30s`) |
| **Base de Datos y PubSub** | `BRAVOHOME_DATABASE_DRIVER` (`sqlite3`\|`postgres`), `BRAVOHOME_DATABASE_SQLITE_PATH` (`./.data/bravohome.db?_pragma=busy_timeout=999&_pragma=journal_mode=WAL&_fk=1&_time_format=sqlite`), `BRAVOHOME_DATABASE_{HOST,PORT,USERNAME,PASSWORD,DATABASE}`, `BRAVOHOME_DATABASE_SSL_MODE` (`require`), `BRAVOHOME_DATABASE_SSL_{ROOT_CERT,CERT,KEY}`, `BRAVOHOME_DATABASE_PUB_SUB_CONN_STRING` (`mem://{{ .Topic }}`) |
| **Storage** | `BRAVOHOME_STORAGE_CONN_STRING` (`file:///./`, o `s3://`, `gs://`, `azblob://`, `mem://`), `BRAVOHOME_STORAGE_PREFIX_PATH` (`.data`; `data` en Docker) |
| **Seguridad y Auth** | **`BRAVOHOME_AUTH_API_KEY_PEPPER`** (**OBLIGATORIO, >= 32 bytes**, genera HMAC de API keys), `BRAVOHOME_AUTH_RATE_LIMIT_ENABLED` (`true`), `BRAVOHOME_AUTH_RATE_LIMIT_WINDOW` (`1m`), `BRAVOHOME_AUTH_RATE_LIMIT_MAX_ATTEMPTS` (`5`), `BRAVOHOME_AUTH_RATE_LIMIT_BASE_BACKOFF` (`10s`), `BRAVOHOME_AUTH_RATE_LIMIT_MAX_BACKOFF` (`5m`), `UNSAFE_DISABLE_PASSWORD_PROJECTION` (solo dev/tests: `"yes_i_am_sure"`) |
| **Opciones** | `BRAVOHOME_OPTIONS_HOSTNAME`, `BRAVOHOME_OPTIONS_CURRENCY_CONFIG`, `BRAVOHOME_OPTIONS_ALLOW_REGISTRATION` (`true`), `BRAVOHOME_OPTIONS_AUTO_INCREMENT_ASSET_ID` (`true`), `BRAVOHOME_OPTIONS_GITHUB_RELEASE_CHECK` (`true`), `BRAVOHOME_OPTIONS_ALLOW_ANALYTICS` (`false`), `BRAVOHOME_OPTIONS_ALLOW_LOCAL_LOGIN` (`true`), `BRAVOHOME_OPTIONS_TRUST_PROXY` (`false`) |
| **OIDC** | `BRAVOHOME_OIDC_ENABLED` (`false`), `BRAVOHOME_OIDC_ISSUER_URL`, `BRAVOHOME_OIDC_DISCOVERY_URL`, `BRAVOHOME_OIDC_CLIENT_ID`, `BRAVOHOME_OIDC_CLIENT_SECRET`, `BRAVOHOME_OIDC_SCOPE` (`openid profile email`), `BRAVOHOME_OIDC_ALLOWED_GROUPS`, `BRAVOHOME_OIDC_{GROUP,EMAIL,NAME,EMAIL_VERIFIED}_CLAIM`, `BRAVOHOME_OIDC_BUTTON_TEXT` (`Sign in with OIDC`), `BRAVOHOME_OIDC_STATE_EXPIRY` (`10m`), `BRAVOHOME_OIDC_REQUEST_TIMEOUT` (`30s`), `BRAVOHOME_OIDC_AUTO_REDIRECT` (`false`), `BRAVOHOME_OIDC_VERIFY_EMAIL` (`false`) |
| **IA Integrada** | `BRAVOHOME_AI_GEMINI_API_KEY`, `BRAVOHOME_AI_VISION_API_KEY`, `BRAVOHOME_AI_GEMINI_MODEL` (`gemini-3.8-flash`), `BRAVOHOME_AI_COUNTRY`, `BRAVOHOME_AI_CURRENCY`, `BRAVOHOME_AI_PREFERRED_SHOP` (`amazon`), `BRAVOHOME_AI_TIMEOUT` (`180s`) |
| **Búsqueda** | `BRAVOHOME_SEARCH_DRIVER` (`database`\|`meilisearch`), `BRAVOHOME_SEARCH_MEILISEARCH_HOST` (`http://localhost:7700`), `BRAVOHOME_SEARCH_MEILISEARCH_API_KEY`, `BRAVOHOME_SEARCH_MEILISEARCH_INDEX` (`bravohome_entities`), `BRAVOHOME_SEARCH_MEILISEARCH_MAX_HITS` (`1000`) |
| **Etiquetas y Thumbnails** | `BRAVOHOME_LABEL_MAKER_{WIDTH(526),HEIGHT(200),PADDING(32),MARGIN(32),FONT_SIZE(32.0),DYNAMIC_LENGTH(true),PRINT_COMMAND,ADDITIONAL_INFORMATION,LABEL_SERVICE_URL,LABEL_SERVICE_TIMEOUT,REGULAR_FONT_PATH,BOLD_FONT_PATH}`; `BRAVOHOME_THUMBNAIL_ENABLED` (`true`), `BRAVOHOME_THUMBNAIL_WIDTH` (`500`), `BRAVOHOME_THUMBNAIL_HEIGHT` (`500`) |
| **Barcode APIs y Mailer** | `BRAVOHOME_BARCODE_TOKEN_BARCODESPIDER`, `BRAVOHOME_BARCODE_OPEN_FOOD_FACTS_CONTACT`; `BRAVOHOME_MAILER_{HOST,PORT,USERNAME,PASSWORD,FROM}` |
| **Notifiers SSRF** | `BRAVOHOME_NOTIFIER_ALLOW_NETS`, `BRAVOHOME_NOTIFIER_BLOCK_NETS`, `BRAVOHOME_NOTIFIER_BLOCK_LOCALHOST` (`true`), `BRAVOHOME_NOTIFIER_BLOCK_LOCAL_NETS` (`false`), `BRAVOHOME_NOTIFIER_BLOCK_BOGON_NETS` (`true`), `BRAVOHOME_NOTIFIER_BLOCK_CLOUD_METADATA` (`true`), `BRAVOHOME_NOTIFIER_DNS64_NETS` (`64:ff9b::/96;64:ff9b:1::/48`) |
| **OpenTelemetry** | `BRAVOHOME_OTEL_ENABLED` (`false`), `BRAVOHOME_OTEL_SERVICE_NAME` (`bravohome`), `BRAVOHOME_OTEL_EXPORTER` (`otlp`\|`stdout`\|`none`), `BRAVOHOME_OTEL_ENDPOINT`, `BRAVOHOME_OTEL_PROTOCOL` (`grpc`\|`http`), `BRAVOHOME_OTEL_HEADERS`, `BRAVOHOME_OTEL_METRICS_INTERVAL` (`15s`), `BRAVOHOME_OTEL_SAMPLE_RATE` (`1.0`), `BRAVOHOME_OTEL_INSECURE` (`false`), `BRAVOHOME_OTEL_ENABLE_{METRICS,LOGGING,DATABASE_TRACING,HTTP_TRACING}` (`true`), `BRAVOHOME_OTEL_PROXY_ENABLED` (`true`) |

### 7.2 Variables de Entorno de `bravohome-ai`
`PORT` (`8080`), `BRAVOHOME_URL` (`http://bravohome:7745`), `GEMINI_API_KEY` (requerida), `GEMINI_MODEL` (`gemini-3.8-flash`), `AI_COUNTRY` (`Spain`), `AI_CURRENCY` (`EUR`), `AI_PREFERRED_SHOP` (`amazon.es`).

### 7.3 Docker Multi-Stage (3 Variantes) y `Taskfile.yml`
- **Pipeline de 5 etapas** (`linux/amd64`, `linux/arm64`, `linux/arm`):
  1. `frontend-dependencies` (`node:22-alpine` + `pnpm@10`, `--frozen-lockfile`).
  2. `frontend-builder` (`pnpm build` → `.output/public`).
  3. `builder-dependencies` (`golang:alpine`, caché `go.mod`/`go.sum`).
  4. `builder` (copia `.output/public` en `backend/app/api/static/public`, compila `CGO_ENABLED=0` con `-ldflags "-s -w -X main.version=... -X main.commit=... -X main.buildTime=..."`).
  5. **Imagen final**:
     - `Dockerfile`: `alpine:latest`, `ca-certificates wget mosquitto-clients libwebp libavif libheif libjxl`, healthcheck `wget http://localhost:7745/api/v1/status`.
     - `Dockerfile.rootless`: igual con `USER 65532:65532` (`nonroot`).
     - `Dockerfile.hardened`: `gcr.io/distroless/static:nonroot` (`65532`), tag `-tags nodynamic`, binario Go dedicado `/app/healthcheck` (timeout 3s).
- **Flujo `Taskfile.yml`**: `task generate` (`db:generate` Ent → `swag` OpenAPI 3 → `typescript-types`), `task go:lint`, `task go:test`, `task go:test:meilisearch`, `task ui:check`, `task test:ci`, `task test:e2e` (Playwright).

---

## 8. Seguridad Avanzada, Cumplimiento y DevSecOps (OWASP, NIST, MITRE ATT&CK, SDL y OWASP SAMM)

Toda la implementación de **BravoHome** y `bravohome-ai` debe cumplir de forma verificable los siguientes marcos de ingeniería de seguridad:

### 8.1 Controles OWASP (Top 10, ASVS Nivel 2, API Security Top 10:2023 y LLM Top 10:2025)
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

### 8.2 Alineación con Marcos NIST
- **NIST SP 800-63B (Identidad Digital — AAL2)**:
  - Contraseñas de **mínimo 12 caracteres** (soportando passphrases hasta 128 caracteres y espacios Unicode), sin reglas obsoletas de composición obligatoria ni rotación periódica forzada; validación opcional contra listas de contraseñas comprometidas; hashing **Argon2id** (`m=65536 KiB, t=3, p=2`); bloqueo por tasa exponencial; revocación global de sesiones (`logout/all`) tras cambio o restablecimiento de contraseña.
- **NIST CSF 2.0 (Govern, Identify, Protect, Detect, Respond, Recover)**:
  - *Govern & Identify*: inventario de activos y dependencias mediante **SBOM** (CycloneDX/SPDX) y clasificación de datos (PII, credenciales, adjuntos).
  - *Protect*: Clean Architecture, mínimo privilegio (`owner` vs `user`, contenedor non-root `65532`), cifrado en tránsito (TLS 1.3 en reverse proxy / `ssl_mode=require` en PostgreSQL) y protección de secretos (`_FILE`).
  - *Detect*: `SecurityAuditLogger` estructurado en JSON/OTel registrando (sin secretos ni PII sensible) eventos críticos: `auth.login.success|failure`, `auth.oidc.callback`, `auth.password.reset`, `apikey.create|revoke`, `tenant.access.denied`, `group.member.removed`, `inventory.wiped`, `export.created|downloaded`, `import.started|failed`, `ssrf.blocked`.
  - *Respond & Recover*: revocación inmediata de sesiones/API keys, backups ZIP verificables con integridad de esquema (`manifest.json`), SQLite WAL y procedimientos documentados de rotación de `BRAVOHOME_AUTH_API_KEY_PEPPER` y respuesta a CVEs.
- **NIST SSDF (SP 800-218) & SP 800-53 Rev. 5**:
  - Controles implementados: `AC-3`/`AC-6` (control de acceso y mínimo privilegio), `AU-2`/`AU-9` (auditoría inmutable), `IA-5` (gestión de autenticadores), `SC-8`/`SC-13` (criptografía aprobada), `SI-10` (validación de entradas), `PW`/`PS`/`RV` del SSDF automatizados en CI.

### 8.3 Modelado de Amenazas basado en MITRE ATT&CK (Enterprise)
| Técnica MITRE ATT&CK | Escenario de Ataque en BravoHome | Mitigación Arquitectónica Obligatoria | Detección / Telemetría |
|---|---|---|---|
| **T1110** Brute Force / Credential Stuffing | Ataques automatizados contra `/v1/users/login`, `/reset-password` o `/register` | `authLimiter` con backoff exponencial (10s→5m), `registerLimiter`, Argon2id costoso en memoria, timing equalization | Alerta OTel/Audit en picos de `auth.login.failure` y HTTP `429` |
| **T1552** Unsecured Credentials | Filtración de BD SQLite/Postgres, logs o variables de entorno con API keys/secretos | API keys con HMAC-SHA256 + pepper externo (`>=32B`), secretos montados por `BRAVOHOME_*_FILE`, `MarshalJSON` `[REDACTED]`, `gitleaks` en CI | Escaneo continuo de secretos en repositorios y revisión de logs |
| **T1539 / T1550.001** Steal Session Cookie / Alternate Auth | Robo XSS de sesión o abuso de `access_token` en URLs/Referer | Cookies `HttpOnly`/`Secure`/`SameSite`, CSP estricta + `DOMPurify`, `?access_token` limitado exclusivamente al rol `attachments`, API keys prohibidas en query/cookies | Registro de `user_agent`/IP anómalo y revocación vía `/logout/all` |
| **T1190** Exploit Public-Facing App (SSRF, XSS, Zip Slip, CSV/Cmd Inj.) | Subida de SVG/ZIP maliciosos, webhooks a `169.254.169.254`, fórmulas maliciosas CSV o inyección en `PRINT_COMMAND` | Sanitización SVG + CSP sandbox, validación anti-Zip Slip y límites de descompresión, `publicOnlyDialer` + DNS64, neutralización CSV, `exec.Command` sin shell | Eventos `ssrf.blocked`, fallos de importación y alertas DAST/WAF |
| **T1059** Command & Scripting Interpreter | Ejecución de shell tras compromiso de contenedor | Imagen `Dockerfile.hardened` basada en `gcr.io/distroless/static:nonroot` (sin `/bin/sh` ni `wget`), usuario `65532`, `readOnlyRootFilesystem: true`, `cap_drop: [ALL]` | Verificación de políticas de runtime (Falco/Seccomp/AppArmor) |
| **T1195.002** Supply Chain Compromise | Dependencia comprometida en Go, npm/pnpm o imagen base Docker | `go.sum` verificado, `pnpm install --frozen-lockfile`, imágenes base pinneadas por SHA256 digest, `govulncheck`, `trivy`, SBOM + firma `cosign` | Fallo de CI en CVEs `HIGH/CRITICAL` o fallo de verificación de firma |
| **T1485** Data Destruction | Borrado malicioso masivo vía `wipe-inventory` o `DELETE /v1/groups` | Doble control `ownerMW` + verificación en caso de uso, bloqueo en modo demo, confirmación explícita en UI, backups ZIP automáticos/manuales | Alerta de alta severidad en evento `inventory.wiped` y `group.deleted` |

### 8.4 Microsoft SDL y OWASP SAMM v2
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

### 8.5 Prácticas DevSecOps y Endurecimiento de Despliegue
- **Gates obligatorios en CI/CD**:
  1. **Secret Scanning**: `gitleaks` en pre-commit y CI.
  2. **Architectural Fitness Tests**: test automatizado en Go que falla si cualquier paquete en `internal/domain/` importa librerías de `adapters/`, `infrastructure/` o terceros.
  3. **SAST**: `golangci-lint` (con `gosec`, `errcheck`, `bodyclose`, `noctx`) + `semgrep` (reglas OWASP Go/TypeScript/Vue).
  4. **SCA y Supply Chain**: `govulncheck ./...`, `pnpm audit --audit-level=high`, generación de SBOM (`syft`), escaneo de imagen (`trivy image --severity HIGH,CRITICAL --exit-code 1`) y firma de artefactos (`cosign`).
  5. **Fuzzing Continuo**: `go test -fuzz` obligatorio sobre importador CSV, descompresor ZIP (`collection_import`), sanitizador SVG, normalizador `bh_fold` y parser JSON de IA.
  6. **DAST**: ejecución de `OWASP ZAP` (baseline + API scan con OpenAPI 3) contra contenedor efímero en CI.
- **Hardening del Contenedor en Producción (`docker-compose.yml` / Kubernetes)**:
  - `user: "65532:65532"`, `read_only: true` (con volumen montado solo en `/data` y `tmpfs` en `/tmp`), `security_opt: ["no-new-privileges:true"]`, `cap_drop: ["ALL"]`, límites de `memory`/`cpus`/`pids_limit`.

---

## 9. Plan de Construcción por Fases y Criterios de Aceptación

Implementa el proyecto estrictamente en este orden, validando cada fase antes de avanzar a la siguiente:

1. **Fase 1 — Capa Domain y Puertos (Clean Architecture)**: Define `go.mod`, `internal/domain/` (entidades puras, value objects `AssetID`/`TenantID`/`DateOnly`, errores de dominio e invariantes sin imports externos) e `internal/application/ports/{in,out}` (incluyendo `UnitOfWork` y `SecurityAuditLogger`). Añade el test de arquitectura que prohíbe imports externos en `internal/domain/`.
2. **Fase 2 — Persistencia y Migraciones Duales**: Implementa `internal/infrastructure/sqlite` (`bh_fold`), los 19 esquemas Ent en `internal/adapters/outbound/persistence/ent/schema/`, genera Ent, crea las migraciones Goose equivalentes para SQLite3 y PostgreSQL, e implementa los 14 adaptadores Repository + `UnitOfWork` con aislamiento obligatorio por `tenantID`.
3. **Fase 3 — Seguridad, Config, Multi-Tenancy y Auditoría (OWASP/NIST)**: Implementa `internal/infrastructure/config` (`.env`, `_FILE`, redacción JSON), `internal/adapters/outbound/security` (Argon2id NIST 800-63B + HMAC API Keys + OIDC PKCE + guardia SSRF `publicOnlyDialer`/DNS64 + sanitizador SVG), `SecurityAuditLogger`, `AuthUseCase` y middleware `mwAuthToken`/`mwTenant`/`mwGroupOwner`/`SecurityHeaders`/RateLimiters.
4. **Fase 4 — Casos de Uso Core, Búsqueda Dual y Tiempo Real**: Implementa los casos de uso (`Entities`, `Groups`, `Tags`, `Templates`, `Maintenance`), `EventBus`, `DatabaseSearchAdapter`, `MeilisearchAdapter` (con política TLS y debounce 2s) y hub WebSocket Melody.
5. **Fase 5 — Adjuntos, Reportes, CSV, Backups ZIP y Workers**: Implementa `GoCloudBlobAdapter` + BLAKE3, workers PubSub (`thumbnails` EXIF con límite 10,000 px, `collection_export`, `collection_import` con remapeo de UUIDs y protección anti-Zip Slip/Zip Bomb), CSV formula-safe con filas de ubicación, y notificaciones diarias 08:00 con Shoutrrr SSRF-safe.
6. **Fase 6 — Motor de Etiquetas e Integraciones Externas**: Implementa `labelmaker` (render Fabric.js → PNG/PDF `fpdf`, 7 formatos de barras, presets, CLI `exec.Command` sin shell), búsqueda multi-fuente de códigos de barras, `ai-lookup` (Gemini), `picture-lookup` (Cloud Vision + Gemini, con defensas OWASP LLM Top 10) y `/v1/location-icons` (Iconify + upload sanitizado).
7. **Fase 7 — OpenAPI + Frontend SPA Clean Architecture y Apple Liquid Glass**: Genera Swagger/OpenAPI 3 y `data-contracts.ts`; estructura `frontend/` en `domain/`, `application/`, `adapters/` y `ui/`; configura Nuxt 4 SPA, Tailwind, shadcn-vue/Reka UI, el sistema de diseño **Apple Liquid Glass (iOS 26 / macOS Tahoe)** (fondo *mesh-gradient*, `blur(24px) saturate(180%)`, bordes especulares `1px`, *squircles* `24px–32px`, tipografía `SF Pro Display`, micro-interacciones `cubic-bezier(0.22, 1, 0.36, 1)`, toggle **Light Glass / Dark Glass** + 29 temas HSL), `set-theme.js`, i18n (ICU), PWA, Pinia stores, `useUserApi`, `useServerEvents` y `useViewPreferencesSync`.
8. **Fase 8 — Vistas Principales y Módulos Especializados del Frontend**: Implementa `layouts/default.vue` (con dock flotante en píldora móvil/escritorio y cápsula activa iluminada), `DialogProvider` (31 diálogos), Command Palette (`Ctrl+\``), las 32 páginas, `Entity/CreateModal.vue` (paneles IA), TanStack Table con acciones masivas, Editor Visual Fabric.js v7 (autofit, 17 placeholders, undo/redo, batch/rango), Escáner Modal (`@zxing/library`) + Escáner AR (Web Worker + homografía `matrix3d`), `Location/IconPicker.vue` y el driver Web Bluetooth `use-supvan-printer.ts`.
9. **Fase 9 — Sidecar `bravohome-ai`, Docker Endurecido y Pipeline DevSecOps**: Implementa `bravohome-ai/{server.js,inject.js,Dockerfile,docker-compose.yml}` (con SSRF guard), los 3 Dockerfiles multi-stage (`standard`, `rootless`, `hardened` distroless `65532` + `/app/healthcheck`), `docker-compose.yml` endurecido (`read_only`, `cap_drop: ALL`, `no-new-privileges`), `Taskfile.yml` y el workflow CI/CD DevSecOps (gitleaks, semgrep, gosec, govulncheck, fuzzing, syft SBOM, trivy, cosign, OWASP ZAP).
10. **Fase 10 — Criterios de Aceptación y Gates de Verificación Final**:
    - [ ] **Clean Architecture**: el test de arquitectura confirma 0 imports externos en `internal/domain/` y ningún handler HTTP accede directamente a Ent o SQL.
    - [ ] **Build & Runtime**: `CGO_ENABLED=0` compila el binario único embebiendo `.output/public`, sirve `/api/v1/status` con `title: "BravoHome"` y pasa healthcheck en `Dockerfile.hardened` distroless (`65532`, rootfs solo lectura).
    - [ ] **Calidad Funcional**: pruebas unitarias, integración (`-race` en SQLite3 y PostgreSQL), Vitest y E2E Playwright (login, editor de etiquetas, wipe inventory) pasan al 100%.
    - [ ] **Seguridad OWASP / NIST / MITRE ATT&CK**: tests negativos verifican bloqueo de BOLA cross-tenant, SSRF (incl. DNS64 y metadatos cloud) en notifiers/IA/sidecar, Zip Slip, SVG XSS, CSV formula injection, rechazo de API keys por cookie/query, bloqueo de arranque si `BRAVOHOME_AUTH_API_KEY_PEPPER < 32` y emisión de eventos en `SecurityAuditLogger`.
    - [ ] **UI/UX Apple Liquid Glass**: verificado en escritorio y móvil el fondo *mesh-gradient*, contenedores con `backdrop-filter: blur(24px) saturate(180%)`, bordes especulares `1px`, *squircles* (`24px–32px`), dock flotante en píldora con cápsula iluminada, contraste `#FFFFFF`/`#111111`, transiciones `cubic-bezier(0.22, 1, 0.36, 1)` (`scale(1.02)`) y conmutación instantánea sin FOUC entre Light Glass y Dark Glass.
    - [ ] **DevSecOps**: `gitleaks`, `golangci-lint`/`gosec`, `semgrep`, `govulncheck`, `pnpm audit`, fuzz tests, `trivy` (0 `HIGH/CRITICAL`), SBOM generado y `OWASP ZAP` pasan sin hallazgos bloqueantes.
