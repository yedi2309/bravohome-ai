# typegen

Normaliza la salida de swag v2 (`.data/swag/swagger.json`) y genera el contrato publicado y los tipos del frontend ([ADR-016](../../../../docs/adr/016-openapi-y-base-del-frontend.md)):

- `internal/adapters/inbound/http/apidocs/openapi.json` (Swagger UI, embebido)
- `docs/api/openapi.json`
- `frontend/adapters/api/types/data-contracts.ts`

```bash
task generate          # swag + typegen
task generate:check    # falla si algún fichero está desactualizado (CI)
```
