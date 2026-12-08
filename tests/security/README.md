# security

Pruebas negativas de seguridad y configuración del DAST (Fase 9, [ADR-018](../../docs/adr/018-sidecar-docker-y-devsecops.md)).

## OWASP ZAP

`zap/rules.tsv` fija qué alertas bloquean el pipeline (`FAIL`), cuáles solo avisan (`WARN`) y cuáles se ignoran con su motivo (`IGNORE`). El job `dast` de CI arranca la imagen `Dockerfile.hardened` y ejecuta:

- **Baseline** (pasivo) contra la SPA: `zaproxy/action-baseline`.
- **API scan** (activo) con el contrato OpenAPI servido en `/swagger/doc.json`: `zaproxy/action-api-scan`.

En local, con la app en `:7745`:

```bash
docker run --rm --network host -v "$PWD/tests/security/zap:/zap/wrk" ghcr.io/zaproxy/zaproxy:stable \
  zap-baseline.py -t http://localhost:7745 -c rules.tsv -I
```

## Dónde están las pruebas negativas

Las pruebas viven junto al código que verifican; esta tabla es el índice.

| Control | Pruebas |
|---|---|
| BOLA entre colecciones | `backend/internal/adapters/outbound/persistence/**/isolation_test.go`, `backend/internal/integration` |
| SSRF (DNS64, metadatos cloud, redirecciones) | `backend/internal/adapters/outbound/security/*_test.go`, `bravohome-ai/test/ssrf.test.js` |
| API key por cookie o query rechazada | `backend/internal/adapters/inbound/http/mid/*_test.go` |
| Fuerza bruta (429 + Retry-After) | `backend/internal/adapters/inbound/http/mid/*_test.go`, `bravohome-ai/test/server.test.js` |
| Zip Slip / Zip Bomb, CSV formula injection | `backend/internal/adapters/outbound/reporting/*_test.go` (+ fuzzing) |
| SVG XSS | `backend/internal/adapters/outbound/security/*_test.go` (+ `FuzzSanitizeSVG`) |
| Prompt injection y salida del LLM | `backend/internal/adapters/outbound/ai/*_test.go`, `bravohome-ai/test/gemini.test.js` |
| CSRF por origen en el sidecar | `bravohome-ai/test/server.test.js`, `tests/e2e/specs/sidecar.spec.ts` |
| Pepper < 32 bytes bloquea el arranque | `backend/internal/infrastructure/config/*_test.go` |
