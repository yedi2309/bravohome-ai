# integration

Integración de la API contra SQLite3 y PostgreSQL, aislamiento entre colecciones, SSRF y Meilisearch.

Los tests de integración de Go viven dentro del módulo, porque necesitan importar paquetes `internal/`:

- `backend/internal/integration/`: pila HTTP completa (router, middleware, casos de uso, seguridad y repositorios Ent sobre SQLite). Cubre registro, login, sesiones, API keys, suplantación de colección, rate limiting, recuperación de contraseña, cabeceras de seguridad y CSRF.
- `backend/internal/adapters/outbound/persistence/ent/repo/`: repositorios contra SQLite y PostgreSQL (`BRAVOHOME_TEST_POSTGRES_DSN`).

Esta carpeta queda para suites externas al módulo Go (ZAP, colecciones HTTP).
