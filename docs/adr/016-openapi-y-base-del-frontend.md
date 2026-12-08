# ADR-016: Contrato OpenAPI y base del frontend

- **Fecha:** 2026-12-08
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

La Fase 7 genera el contrato OpenAPI 3 del backend y los tipos TypeScript que consume la SPA, y monta la base del frontend: Nuxt 4 en modo SPA, las cuatro capas de Clean Architecture, el sistema de diseño Liquid Glass con 31 temas, i18n, PWA, los 3 stores Pinia y los composables `useUserApi`, `useServerEvents` y `useViewPreferencesSync`. La especificación fija las herramientas y las versiones. No dice cómo garantizar que el contrato y los tipos no se desvíen del código ni cómo hacer verificable la regla de dependencias en el frontend.

## Decisiones

### Contrato OpenAPI

1. **swag v2 en lugar de v1.16.** swag v1 solo genera Swagger 2.0. OpenAPI 3.1 requiere swag v2 (`v2.0.0-rc5`, la última publicada). `task setup` y CI instalan esa versión.
2. **Normalización con `cmd/tools/typegen`.** swag v2 emite tres defectos que el tool corrige antes de publicar:
   - cuerpos JSON como `oneOf: [{type: object}, {$ref}]`;
   - formularios multipart como `oneOf` dentro de `application/x-www-form-urlencoded`;
   - ningún campo anulable.

   typegen lee los structs de los DTOs con `go/ast`. Marca como `null` los campos puntero y los que llevan la extensión `x-nullable` (`v1.OptionalID`). En los esquemas que solo aparecen en respuestas, `required` pasa a ser la lista de campos que el JSON siempre incluye (todos salvo `omitempty`). Falla si un esquema de `v1` o `web` no tiene struct, si dos esquemas dan el mismo nombre TypeScript o si una `$ref` no existe.
3. **Un contrato, tres copias generadas.** El resultado se escribe en `internal/adapters/inbound/http/apidocs/openapi.json` (embebido en el binario), en `docs/api/openapi.json` (Docs as Code) y como `frontend/adapters/api/types/data-contracts.ts`. Las escrituras son atómicas (temporal + rename) por el problema de bytes NUL de Synology Drive. `typegen -check` (en `task generate:check` y en CI) falla si alguno está desactualizado.
4. **Overrides de value objects.** `backend/.swaggo` mapea `vo.ID`, `vo.AssetID` y `vo.DateOnly` a `string`. swag v2 rc5 solo aplica la clave corta `paquete.Tipo` en campos de struct.
5. **Swagger UI sin `http-swagger`.** `http-swagger/v2` arrastra swag v1 y sus dependencias `go-openapi` antiguas, y su página usa un script en línea. Se sirven los ficheros de `swaggo/files/v2` con un `swagger-initializer.js` propio que carga `./doc.json`. La CSP de `/swagger/*` es `script-src 'self'`, sin `unsafe-inline` ni `unsafe-eval`. Los `.map` no se sirven.
6. **Paridad ruta–contrato.** `TestOpenAPIMatchesRouter` recorre el router Chi con `chi.Walk` y lo compara con el documento embebido. Una ruta sin anotar o una anotación sin ruta rompen el build. Al introducirlo detectó `GET /v1/ws/events` sin documentar. En el frontend, `tests/api-contract.spec.ts` comprueba que cada llamada de las clases cliente existe en el contrato y que cada operación tiene método cliente.

### Frontend

7. **Capas en la raíz de `frontend/`.** `srcDir: '.'`, con Nuxt escaneando solo `ui/pages`, `ui/layouts`, `ui/middleware` y `adapters/plugins`. La regla de dependencias es `ui → adapters → application → domain`, y `shared/` no depende de nadie.
   - La capa de aplicación define sus puertos (`application/ports.ts`), que los adaptadores implementan.
   - El composition root es `adapters/plugins/01.composition.ts`, que los registra con `providePorts`. Así los stores y la sincronización de preferencias se prueban con dobles en memoria.
8. **Sin auto-imports.** `components.dirs: []`, como fija la especificación. Además, `imports.autoImport: false`: tampoco Vue, Pinia ni Nuxt se importan implícitamente. Es una desviación consciente de la especificación, que auto-importa los composables: solo con imports explícitos se puede verificar la regla de dependencias. La verifican ESLint (`no-restricted-imports` por capa) y `tests/architecture.spec.ts`, que analiza los imports reales e incluye un autotest para no ser vacuo.
9. **Modelos de dominio propios.** Los stores trabajan con `domain/models.ts`, no con los contratos generados. Los gateways de `adapters/` traducen de unos a otros, y un cambio de la API no pasa de esa capa.
10. **Temas.** Los tokens de los 31 temas viven en `ui/assets/css/themes.css`, con 11 colores base HSL por tema; los demás se derivan en `:root`. La lista está también en `domain/themes.ts` y en `public/set-theme.js`, que no puede importar módulos porque se ejecuta antes del montaje para evitar el FOUC. `tests/themes.spec.ts` comprueba que las tres coinciden y que cada tema cumple WCAG AA (4,5:1) en texto/fondo, primario, secundario, acento, texto atenuado y destructivo.
11. **Sincronización de preferencias.** La fusión a tres bandas usa como base la última versión sincronizada, guardada en `localStorage` junto a las preferencias para sobrevivir a recargas.
    - **Sin base** (dispositivo nuevo), gana el servidor.
    - **Servidor vacío** (usuario nuevo), se suben las locales.
    - **Conflicto real**, gana el dispositivo y se informa del campo.
    - **Control de revisión:** cada subida incrementa un contador, y una lectura que se solapa con una subida se descarta y se repite, porque podría devolver un estado anterior al cambio propio.
    - **Sin sincronizar:** `itemDisplayView` y `shownMultiTabWarning` nunca se envían ni se reciben.
12. **Sesión.** La SPA nunca lee ni guarda el token de sesión: viaja en la cookie HttpOnly y las peticiones usan `credentials: 'same-origin'`.
    - Solo se leen `bh.auth.session` (middleware `auth`) y `bh.auth.attachment_token` (subprotocolo WebSocket y `<img src>`).
    - Un 401 global borra el indicador de sesión, cierra el WebSocket, para la sincronización y vuelve a `/`.
    - Un 403 descarta la colección activa.
13. **i18n ICU.** vue-i18n con un `messageCompiler` basado en `intl-messageformat`, sin `eval` ni `new Function` y por tanto compatible con una CSP estricta. vue-i18n marca el compilador propio como experimental, pero es la vía que documenta para ICU. Se entregan `es` y `en`; los otros 42 locales quedan para la fase de relleno, y un test exige que todos los ficheros tengan las mismas claves.
14. **PWA.** Los iconos son SVG (`any` y `maskable`). La caché `NetworkFirst` de 24 h para `GET /api` excluye `/api/v1/users/*` y el WebSocket: la sesión y el perfil no deben servirse desde caché.

### Versiones y entorno

15. **vue-router 5.** Nuxt 4.4.7 depende de `vue-router ^5.1.0`. Declarar el `^4.6.4` de la especificación instalaba una segunda copia, con dos routers en ejecución. No se declara: se usa la de Nuxt (5.6).
16. **`node-linker=hoisted`.** En una carpeta de Synology Drive, las junctions del linker aislado de pnpm hacían cada acceso unas 200 veces más lento: listar los ficheros de vue-tsc pasaba de 2 s a 7 min. Una junction hacia una carpeta local tampoco funciona, porque pnpm recibe `ENOTDIR`. `frontend/.npmrc` usa el linker plano, que se comporta igual en Linux y en CI. A cambio, se pierde la protección de pnpm contra dependencias fantasma.
17. **tsconfig.** Con `srcDir: '.'`, Nuxt incluye `../**/*` y solo excluye `../../node_modules`. `typescript.tsConfig.exclude` añade `../node_modules`. Además se activa `noUncheckedIndexedAccess`.

## Consecuencias

- Cambiar un DTO o una ruta obliga a ejecutar `task generate`; si no, fallan CI (`typegen -check`), el test de paridad del router y el contrato del frontend.
- Desarrollar el frontend es algo más verboso (hay que importar `ref`, `computed` o `definePageMeta`), pero un import entre capas prohibido falla en lint y en Vitest.
- La Fase 8 debe tener en cuenta que el `index.html` de Nuxt incluye un script en línea (`window.__NUXT__`). Al servir la SPA desde el binario hará falta una CSP con hash, o mover esa configuración.
- La página `/` es provisional: muestra el sistema de diseño y el estado de la instancia, y la Fase 8 la sustituye por el login.
