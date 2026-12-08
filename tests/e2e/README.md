# e2e

Pruebas end-to-end con Playwright contra el binario con la SPA embebida (Fase 8, [ADR-017](../../docs/adr/017-vistas-modulos-y-spa-embebida.md)).

| Spec | Cubre |
|---|---|
| `login.spec.ts` | Inicio y cierre de sesión, cookie HttpOnly, error genérico y vuelta a la ruta protegida |
| `label-editor.spec.ts` | Editor Fabric.js: texto + QR, Ctrl+S, vista previa del servidor y deshacer |
| `wipe-inventory.spec.ts` | Danger Zone con confirmación escrita; un miembro no la ve y recibe 403 |
| `visual.spec.ts` | 7 vistas en Light/Dark Glass, en escritorio y móvil, sin desbordamiento ni errores de consola o CSP |

```bash
task build                                  # binario con la SPA
BRAVOHOME_E2E_URL=http://localhost:7745 task test:e2e
# o dejar que Playwright arranque el binario:
BRAVOHOME_E2E_BINARY=../../backend/bin/bravohome task test:e2e
PW_CHANNEL=msedge pnpm exec playwright test # usa el navegador del sistema
```

La instancia necesita el registro abierto y **no** puede estar en modo demo, porque el backend prohíbe Wipe Inventory en demo. El sidecar se probará en la Fase 9.
