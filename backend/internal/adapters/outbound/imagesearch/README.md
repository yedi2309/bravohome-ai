# imagesearch

Implementa `out.ImageSearch`: busca fotos de un producto a partir de su descripción (botón «Buscar fotos» del alta y de la edición de artículos).

| Proveedor | Coste y clave | Cobertura | Configuración |
|---|---|---|---|
| Wikipedia (`pageimages`), en el idioma de la persona y en inglés | Gratis, sin clave | Productos con artículo propio | `BRAVOHOME_IMAGE_SEARCH_WIKIMEDIA` (por defecto `true`) |
| Wikimedia Commons (`filetype:bitmap`) | Gratis, sin clave; fotos con licencia libre | Fotos subidas por la comunidad | La misma |
| SearXNG propio (`categories=images&format=json`) | Gratis, autoalojado | La web (Bing, Google, DuckDuckGo…) | `BRAVOHOME_IMAGE_SEARCH_SEARXNG_URL` |

- Los proveedores se consultan en paralelo con un plazo total de 12 s. Los resultados se mezclan en este orden: Wikipedia, SearXNG y Commons. Se quitan las URLs repetidas, se descargan como mucho 12 fotos y se devuelven 8, primero las que encajan en los marcos de la SPA (4:3 y 1:1; ver `rank.go`). Dentro de cada grupo se conserva el orden de relevancia.
- Cada foto se descarga con `webfetch.Fetcher` y la guardia SSRF `publicOnly`, hasta un máximo de 2 MB. Solo se aceptan imágenes raster, nunca SVG, y se devuelven como data URL. El navegador no se conecta nunca a terceros.
- La URL de SearXNG la configura el administrador y puede estar en la red local. Por eso su cliente solo bloquea los metadatos cloud y las redes reservadas. Las fotos que devuelve SearXNG se descargan siempre con la guardia `publicOnly`.
- El servicio solo propone fotos: la persona elige cuáles añadir y se suben como adjuntos al guardar. Cada candidata incluye su página de origen y, en Commons, su licencia.
- Si fallan todos los proveedores, la búsqueda devuelve `out.ErrUpstream` (502). Si responden pero no encuentran nada, devuelve una lista vacía.
