# Architecture Decision Records

Registro de las decisiones arquitectónicas de BravoHome. Cada ADR es inmutable una vez aceptado; si una decisión cambia, se crea un ADR nuevo que sustituye al anterior.

Para añadir uno, copia [template.md](template.md) con el siguiente número libre y añádelo a esta tabla.

| ADR | Título | Estado | Fecha |
|---|---|---|---|
| [001](001-stack-base.md) | Selección del stack tecnológico base | Aceptado | 2026-12-07 |
| [002](002-clean-architecture.md) | Clean Architecture con puertos y adaptadores | Aceptado | 2026-12-07 |
| [003](003-modelo-entidad-unificada.md) | Modelo de entidad unificada para artículos y ubicaciones | Aceptado | 2026-12-07 |
| [004](004-sqlite-y-postgres-duales.md) | Soporte dual SQLite3 y PostgreSQL | Aceptado | 2026-12-07 |
| [005](005-tokens-opacos-vs-jwt.md) | Tokens opacos con estado en lugar de JWT | Aceptado | 2026-12-07 |
| [006](006-busqueda-dual-sql-meilisearch.md) | Búsqueda dual: SQL nativo y Meilisearch | Aceptado | 2026-12-07 |
| [007](007-ia-gemini-vision-y-sidecar.md) | IA con Gemini y Cloud Vision, integrada y como sidecar | Aceptado | 2026-12-07 |
| [008](008-liquid-glass-design-system.md) | Sistema de diseño Apple Liquid Glass | Aceptado | 2026-12-07 |
| [009](009-identificadores-en-el-dominio.md) | Identificadores UUID y TenantID implementados en el dominio | Aceptado | 2026-12-07 |
| [010](010-repositorios-y-alcance-multi-tenant.md) | Catálogo de 14 repositorios y su alcance multi-tenant | Aceptado | 2026-12-07 |
| [011](011-decisiones-de-persistencia.md) | Decisiones de implementación de la persistencia | Aceptado | 2026-12-07 |
| [012](012-autenticacion-y-middleware.md) | Decisiones de autenticación, middleware y guardia SSRF | Aceptado | 2026-12-07 |
| [013](013-casos-de-uso-busqueda-y-tiempo-real.md) | Casos de uso core, búsqueda y tiempo real | Aceptado | 2026-12-08 |
| [014](014-adjuntos-backups-y-workers.md) | Adjuntos, CSV, backups ZIP y trabajos en segundo plano | Aceptado | 2026-12-08 |
| [015](015-etiquetas-e-integraciones-externas.md) | Etiquetas, IA, códigos de barras e iconos | Aceptado | 2026-12-08 |
| [016](016-openapi-y-base-del-frontend.md) | Contrato OpenAPI y base del frontend | Aceptado | 2026-12-08 |
| [017](017-vistas-modulos-y-spa-embebida.md) | Vistas, módulos especializados y SPA embebida | Aceptado | 2026-12-08 |
| [018](018-sidecar-docker-y-devsecops.md) | Sidecar bravohome-ai, imágenes Docker y pipeline DevSecOps | Aceptado | 2026-12-08 |
| [019](019-aceptacion-final.md) | Aceptación final y gates de verificación | Aceptado | 2026-12-08 |
| [020](020-ia-local-primero.md) | IA local primero (Ollama) y Gemini como respaldo | Aceptado | 2026-12-22 |
| [021](021-claves-ia-por-usuario.md) | Claves de IA externa por usuario (Gemini, Anthropic, OpenAI, Cloud Vision) | Aceptado | 2026-12-29 |
