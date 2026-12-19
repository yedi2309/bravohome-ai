# bravohome-ai

Sidecar opcional de IA (sección 6 de la especificación, [ADR-018](../docs/adr/018-sidecar-docker-y-devsecops.md)). Es un proxy HTTP/WebSocket que se coloca delante de una instancia de BravoHome y añade el botón **Get info with AI** al modal de creación de artículos. Node 22, sin dependencias npm ni `package.json`.

| Fichero | Función |
|---|---|
| `server.js` | Proxy hacia `BRAVOHOME_URL` con inyección de `<script src="/__ai/inject.js">` en el HTML, puente WebSocket y endpoints `/__ai/health`, `/__ai/inject.js`, `/__ai/inject.css` y `POST /__ai/fill` (Gemini + Google Search) |
| `inject.js` | IIFE del navegador: detecta el modal (`[role=dialog]` con `#photo-uploader`), rellena el formulario y hace el backfill de los datos de compra tras crear |
| `inject.css` | Estilos del panel con las variables CSS de shadcn (la CSP de la SPA no admite estilos en línea) |
| `test/` | `node:test`: proxy, `/__ai/fill`, guardia SSRF, plantilla del prompt y validación de la salida |

```bash
node --test test/*.test.js                  # o: task ai:test
GEMINI_API_KEY=... PORT=7746 BRAVOHOME_URL=http://localhost:7745 node server.js
docker compose up -d                        # delante de una instancia existente
```

Variables: `PORT` (`8080`), `BRAVOHOME_URL` (`http://bravohome:7745`), `GEMINI_API_KEY` o `GEMINI_API_KEY_FILE`, `GEMINI_MODEL` (`gemini-3.8-flash`), `AI_COUNTRY` (`Spain`), `AI_CURRENCY` (`EUR`), `AI_PREFERRED_SHOP` (`amazon.es`), `TRUST_PROXY` (`false`).

**Detrás de otro proxy inverso.** Con `TRUST_PROXY=true`, el sidecar toma la IP del cliente de la entrada más a la derecha de `X-Forwarded-For` y el esquema de `X-Forwarded-Proto`. Esa IP alimenta el rate limit y el `X-Forwarded-For` que recibe BravoHome; el esquema decide si las cookies salen con `Secure`. Actívalo solo si al sidecar únicamente puede llegar ese proxy, por ejemplo publicando el puerto en `127.0.0.1`. Así se hace con el proxy inverso de Synology DSM ([deploy/synology](../deploy/synology/README.md)).

**Requisito del backend.** Arranca BravoHome con `BRAVOHOME_OPTIONS_TRUST_PROXY=true` y no lo publiques en la red sin el proxy delante. El sidecar envía `X-Forwarded-Host`, que el backend usa para comprobar el origen de las peticiones que modifican datos.

**Seguridad.** `/__ai/fill` comprueba, en este orden: mismo origen, JSON, 10 peticiones por minuto e IP, cuerpo de 100 KB como máximo y prompt de 2000 caracteres como máximo; después, la sesión en `GET /api/v1/users/self`. Las fotos y páginas se descargan a través de una guardia SSRF que resuelve el DNS, bloquea redes privadas, metadatos cloud y DNS64/NAT64, y revalida cada redirección. La respuesta de Gemini se valida campo a campo y nunca se guarda sin que la persona pulse **Crear**.
