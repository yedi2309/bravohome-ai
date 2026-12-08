# api

Contrato OpenAPI 3.1 de la API (`openapi.json`), generado por `task generate`: swag v2 lee las anotaciones de los controladores y `backend/cmd/tools/typegen` lo normaliza ([ADR-016](../adr/016-openapi-y-base-del-frontend.md)). No editar a mano: `task generate:check` y CI fallan si no coincide con el código.

El mismo documento se sirve en `/swagger/doc.json` con Swagger UI en `/swagger/` y se traduce a `frontend/adapters/api/types/data-contracts.ts`.
