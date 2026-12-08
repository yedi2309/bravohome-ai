# e2e

Pruebas end-to-end con Playwright contra el binario con la SPA embebida (Fase 8, [ADR-017](../../docs/adr/017-vistas-modulos-y-spa-embebida.md)).

| Spec | Cubre |
|---|---|
| `login.spec.ts` | Inicio y cierre de sesión, cookie HttpOnly, error genérico y vuelta a la ruta protegida |
| `label-editor.spec.ts` | Editor Fabric.js: texto + QR, Ctrl+S, vista previa del servidor y deshacer |
| `wipe-inventory.spec.ts` | Danger Zone con confirmación escrita; un miembro no la ve y recibe 403 |
| `sidecar.spec.ts` | Sidecar `bravohome-ai` real con Gemini falso (`sidecar-harness.cjs`): script inyectado sin errores de CSP, 401 sin sesión, el botón de IA rellena el modal (texto, precio, etiquetas y foto) y el artículo se crea a través del proxy |
| `visual.spec.ts` | 7 vistas en Light/Dark Glass, en escritorio y móvil, sin desbordamiento ni errores de consola o CSP |

```bash
task build                                  # binario con la SPA
BRAVOHOME_E2E_URL=http://localhost:7745 task test:e2e
# o dejar que Playwright arranque el binario:
BRAVOHOME_E2E_BINARY=../../backend/bin/bravohome task test:e2e
PW_CHANNEL=msedge pnpm exec playwright test # usa el navegador del sistema
```

La instancia necesita el registro abierto y **no** puede estar en modo demo, porque el backend prohíbe Wipe Inventory en demo.

Playwright arranca `sidecar-harness.cjs` en `:7746` delante de la instancia (`BRAVOHOME_E2E_SIDECAR_URL` para otro puerto, `BRAVOHOME_E2E_SIDECAR=0` para omitirlo). Con una instancia propia, arráncala con `BRAVOHOME_OPTIONS_TRUST_PROXY=true`: el sidecar envía `X-Forwarded-Host` y sin esa opción las mutaciones fallan la comprobación de origen. En Windows, `BRAVOHOME_E2E_BINARY` debe ser una ruta absoluta a un `.exe`.
