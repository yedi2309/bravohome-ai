# ADR-017: Vistas, módulos especializados y SPA embebida

- **Fecha:** 2026-12-08
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

La Fase 8 construye todas las vistas de la SPA (sección 5.2), el `DialogProvider`, la Command Palette y los módulos especializados de la sección 5.4: el modal de creación con IA, la tabla con acciones masivas, el editor de etiquetas Fabric.js, los escáneres y el driver BLE. También embebe la SPA en el binario y añade los E2E con Playwright. La especificación describe qué hace cada pieza, pero no cómo encajarlas con la regla de dependencias ni con la CSP estricta. Tampoco decide cómo probar hardware que no está en CI: cámara y Bluetooth.

## Decisiones

### SPA embebida y cabeceras

1. **Paquete `http/static` con `//go:embed all:public`.** `task ui:build` copia `frontend/.output/public` a `backend/internal/adapters/inbound/http/static/public/`. Esa carpeta se ignora en git salvo `.gitkeep`, así el backend compila sin la SPA y `static.New()` devuelve `nil`. `task build` hace los dos pasos.
2. **Reglas del handler.**
   - Los ficheros de `/_nuxt/` se sirven `immutable` durante un año. `index.html`, `sw.js` y el manifiesto llevan `no-cache`.
   - Una ruta sin extensión devuelve `index.html`. Una ruta con extensión que no existe devuelve 404, así un script ausente nunca recibe HTML.
   - Los `.map` no se sirven y solo se aceptan GET y HEAD.
3. **Redirecciones de la sección 5.2 en el servidor.** `/items → /search` (308, conserva la query), `/label/:id → /tag/:id` (308) y `/a/:id → /assets/:id` (301). Las páginas Nuxt equivalentes repiten la redirección en el cliente para la navegación interna.
4. **CSP de la SPA por hash.**
   - `script-src 'self' 'wasm-unsafe-eval'` más el SHA-256 de cada script en línea ejecutable de `index.html`. El hash se calcula al arrancar y solo hay uno: la configuración de Nuxt. Los bloques `application/json` no se ejecutan y no lo necesitan.
   - `style-src` admite `'unsafe-inline'`, porque Vue, Fabric.js y el `matrix3d` del escáner AR fijan estilos en línea. Esto no permite ejecutar código.
   - Los únicos orígenes externos son `https://api.iconify.design`, en `img-src` y `connect-src`, para el buscador de iconos.

### Arquitectura del frontend

5. **`DialogProvider` en `ui/composables/use-dialogs.ts`.**
   - 31 `DialogID` con mapas de parámetros y resultados tipados. `openDialog(id, params)` devuelve una promesa con el resultado, o `undefined` si se cancela.
   - El layout monta 12 modales globales. También monta una sola instancia de los diálogos compartidos: acciones masivas, imprimir etiqueta y mantenimiento. Así no se duplican cuando una vista tiene dos listas.
   - Atajos: Ctrl+\` abre la Command Palette; dentro de ella, 1/2/3 crean; fuera de un campo de texto, Shift+1/2/3 crean directamente. Los dígitos se comparan por tecla física (`Digit1`), porque Shift+1 escribe `!`.
6. **`use-collections` en `application/`** con un puerto nuevo, `CollectionsGateway`. La elección de la colección activa es pura: `pickCollection` en `domain/models.ts`. Primero la elegida, luego la predeterminada del usuario y luego la primera.
7. **Sesión en `adapters/composables/use-session.ts`.** Guarda el perfil y `/v1/status`, nunca el token. El middleware `auth` exige la cookie `bh.auth.session`, guarda la ruta de retorno, hidrata `user.self()` y fija la colección. Sin colecciones redirige a `/no-collections`.
8. **Lógica pura en `domain/`, con tests:**
   - los 14 parámetros de `/search` en la URL (`search-query.ts`);
   - el estado del árbol con hashes de 8 caracteres en el fragmento (`tree-state.ts`);
   - las acciones masivas en serie (`bulk.ts`);
   - la clasificación de lo escaneado y la resolución 0/1/N de Asset ID (`scan.ts`);
   - las unidades, los placeholders, el autoajuste por búsqueda binaria y el historial de 50 pasos (`labels.ts`);
   - el protocolo Supvan (`supvan.ts`);
   - el catálogo de 54 iconos con palabras clave (`location-icons.ts`);
   - las columnas y la exportación CSV/JSON con protección contra fórmulas (`table.ts`);
   - el seguimiento AR (`ar-tracker.ts`).

   Los adaptadores de hardware solo hablan con el navegador: `use-barcode-scanner`, `use-supvan-printer`, `use-qr-detector` y `workers/barcode-detector.ts`.
9. **Búsquedas guardadas en las preferencias sincronizadas** (`savedSearches`, como máximo 20). Viajan entre dispositivos con la fusión a tres bandas existente y no necesitan tabla ni endpoint nuevos.
10. **Ningún `v-html`.** Las descripciones y notas se muestran como texto con `white-space: pre-line`. No se incluye `markdown-it` ni `dompurify`, así se elimina la superficie XSS en lugar de sanearla. `tests/architecture.spec.ts` sigue prohibiendo `v-html`.
11. **Iconos.** El catálogo y los iconos de tipos y etiquetas usan `unplugin-icons` + `@iconify-json/mdi`, compilados a componentes. Solo entran en el bundle los 84 usados y no se pide nada a la red. Un icono elegido en la búsqueda de Iconify lo descarga y sanea el backend (`POST /v1/location-icons { iconify }`) y queda como `custom:<sha256>.svg`. El navegador solo consulta la búsqueda pública.
12. **Textos.** 595 claves ICU en `es` y `en`. `tests/i18n.spec.ts` comprueba que toda clave usada en `ui/` existe (las dinámicas como patrón), que los idiomas tienen las mismas claves y que cada mensaje compila con `intl-messageformat`.

### Módulos especializados

13. **IA con revisión humana (OWASP LLM09).** Los paneles "Picture to AI" y "Get info with AI" solo rellenan el formulario. Muestran las fuentes, solo enlazan URLs `http(s)` y llevan el aviso de revisión. Las etiquetas sugeridas se asocian a las existentes por nombre normalizado y las demás se listan sin crearse. La foto se reduce en el cliente a 1600 px en JPEG antes de enviarse.
14. **Código de barras de la creación.** La API no tiene campo de código de barras. Se guarda como campo personalizado `Barcode` en un segundo paso (GET + PUT completo con `toUpdateRequest`), igual que los campos de una plantilla aplicada. Las fotos se suben en serie, la principal primero.
15. **Editor de etiquetas.**
    - El objeto `barcode` del editor es un `Rect` con `format` y `data`, que dibuja un patrón orientativo. El render real lo hace el backend.
    - El lienzo se serializa con `canvas.toObject(['autoFit', 'wordWrap', 'format', 'data'])`.
    - La vista previa "en vivo" del servidor necesita la plantilla guardada (`GET /preview` usa la versión persistida). Por eso cada cambio se autoguarda 500 ms después y luego se pide la vista previa. Ctrl/⌘+S guarda en el acto.
16. **Escáneres.** El modal usa `@zxing/library` y recuerda la cámara en `bravohome:lastUsedDeviceId`. El escáner AR usa `BarcodeDetector` nativo si existe y, si no, el polyfill `barcode-detector` con el WASM de `zxing-wasm` servido desde el propio origen (`?url`), nunca desde un CDN. El worker solo admite una petición en vuelo: si va retrasado, descarta el fotograma en lugar de acumular bitmaps. Un QR de otro origen nunca se navega (phishing por QR); se trata como texto de búsqueda.
17. **BLE Supvan.** El driver rasteriza el PNG de etiqueta rápida del servidor (`/v1/labelmaker/{kind}/{id}`) a 203 DPI y lo centra en los 384 puntos del cabezal. Envía densidad, inicio, datos RLE en tramas de como máximo 512 bytes y fin con corte. No hay impresora en CI: el protocolo se verifica con tests unitarios ida y vuelta (RLE, XOR y troceado por MTU).

### Pruebas E2E

18. **Playwright en `tests/e2e`** con `globalSetup`. El registro está limitado a 5 por minuto e IP, así que solo se registran 2 usuarios (propietario y miembro). Cada test crea su propia colección, sin rate limit, y la activa en las preferencias.
    - Specs: login y retorno a la ruta protegida, editor de etiquetas (texto + QR, Ctrl+S, vista previa y deshacer), Wipe Inventory (confirmación escrita y 403 directo para un miembro) y revisión visual.
    - La revisión visual recorre 7 vistas en Light y Dark Glass, en escritorio y en Pixel 7. Falla si hay desbordamiento horizontal o errores de consola o CSP.
    - La instancia debe estar **sin modo demo**: el backend prohíbe Wipe Inventory en demo, y la UI ahora lo indica y desactiva el botón.

## Consecuencias

- **Positivas:** la SPA y la API viajan en un solo binario con una CSP sin `unsafe-inline` ni `unsafe-eval` en scripts. Toda la lógica de las vistas que no depende del DOM tiene tests unitarios (`516` tests). Los tres flujos críticos del gate tienen E2E reales contra el binario.
- **Negativas:**
  - El binario crece unos 3 MB con la SPA; el WASM del detector ocupa 0,9 MB y solo se descarga si el navegador no tiene `BarcodeDetector`.
  - `POST /v1/entities` exige `entityTypeId`, aunque el contrato lo marca opcional. La UI siempre lo envía. Conviene, o bien un tipo por defecto en el backend, o bien marcarlo obligatorio en el contrato (pendiente).
- **Pendiente:**
  - escáneres y BLE con hardware real (revisión manual);
  - auditoría axe y Lighthouse (Fase 10);
  - los 42 locales restantes;
  - el cliente OpenTelemetry web, que la especificación declara condicional.
