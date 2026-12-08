# frontend

SPA Nuxt 4 (`ssr: false`) con Clean Architecture ([ADR-016](../docs/adr/016-openapi-y-base-del-frontend.md)). Sección 5 de la especificación.

| Carpeta | Capa | Contenido |
|---|---|---|
| `domain/` | Dominio | Modelos y reglas puras: AssetID, contraseñas, fechas, etiquetas, homografía, colores WCAG, temas y preferencias (fusión a tres bandas). Sin Vue ni `fetch`. |
| `application/` | Aplicación | Puertos (`ports.ts`), 3 stores Pinia y `useViewPreferencesSync`. |
| `adapters/` | Adaptadores | Cliente HTTP y 16 clases (`useUserApi`), WebSocket (`useServerEvents`), localStorage, cookies, i18n y el composition root (`plugins/01.composition.ts`). |
| `ui/` | Presentación | Páginas, layouts, componentes shadcn-vue y Liquid Glass, CSS de temas. |
| `shared/` | Transversal | Utilidades puras sin dependencias. |
| `locales/` | Recursos | Mensajes ICU (`es`, `en`). |
| `tests/` | Tests transversales | Arquitectura, temas (WCAG) y contrato con `docs/api/openapi.json`. |

```bash
pnpm install        # node-linker=hoisted (ver .npmrc)
pnpm dev            # proxy /api -> http://localhost:7745
pnpm typecheck && pnpm lint && pnpm test
pnpm build          # nuxt generate -> .output/public
```

`adapters/api/types/data-contracts.ts` es código generado: se regenera con `task generate` desde la raíz.
