# ADR-007: IA con Gemini y Cloud Vision, Integrada y como Sidecar

- **Fecha:** 2026-12-07
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

Catalogar un artículo a mano (nombre, fabricante, modelo, precio, tienda, foto, etiquetas) es lento. Un LLM con búsqueda web puede proponer esos datos a partir de una descripción breve o de una foto. Al mismo tiempo, introduce riesgos nuevos: inyección de prompt, salidas malformadas, SSRF al descargar imágenes sugeridas, fuga de datos y consumo de recursos sin límite (OWASP LLM Top 10).

## Opciones Consideradas

1. **Opción A:** Integración nativa en el backend Go, más un sidecar Node opcional que inyecta la funcionalidad delante de cualquier instancia.
2. **Opción B:** Solo integración nativa.
3. **Opción C:** Solo sidecar externo.
4. **Opción D:** Modelo local autoalojado.

## Decisión

Se elige la **Opción A**:

- **Nativa.** `POST /api/v1/products/ai-lookup` usa Gemini con la herramienta `google_search`. `POST /api/v1/products/picture-lookup` usa Cloud Vision (`WEB_DETECTION`) y después Gemini. Ambos se exponen tras el puerto `AIEnricher`.
- **Sidecar `bravohome-ai`.** Proxy HTTP/WS en Node 22 sin dependencias que inyecta `inject.js` en el HTML y expone `POST /__ai/fill`. Sirve para instalaciones donde las claves de IA deben vivir fuera del contenedor principal. No se despliega si la IA nativa está activa, para no duplicar el botón.

## Justificación

- Gemini con búsqueda web aporta precios y fotos actuales; un modelo local (D) no tiene ese acceso y exige hardware que un NAS no tiene.
- El sidecar desacopla las claves de IA y permite usar la función sin recompilar.

**Controles obligatorios (OWASP LLM Top 10):**

- **LLM01 Inyección de prompt.** El texto del usuario va delimitado entre comillas triples. La respuesta nunca escribe en la base de datos sin que la persona revise y confirme el formulario.
- **LLM02/05 Manejo de salida.** Parseo JSON estricto, truncado de campos, precio validado como número con dos decimales y URLs filtradas.
- **SSRF.** Las imágenes sugeridas se descargan con `publicOnlyDialer`, de 5 KB a 8 MB y sin SVG.
- **Privacidad.** Nunca se envían secretos, tokens ni datos de otras colecciones; solo la descripción y las etiquetas existentes de la colección activa.
- **LLM10 Consumo.** Prompt de 2.000 caracteres como máximo, límite de tasa por usuario y timeouts acotados.

## Consecuencias

### Positivas

- Catalogación mucho más rápida, con revisión humana.
- La IA es opcional: sin claves, los endpoints responden `503` y la interfaz oculta los botones.

### Negativas / Inconvenientes

- Dependencia de un proveedor externo y coste por uso.
- El sidecar depende de la estructura del DOM del modal de creación y puede romperse si la interfaz cambia.
- Dos implementaciones del mismo flujo (Go y Node) que mantener alineadas.

## Referencias

- [Documento de diseño, secuencias 2 y 3 y sección 6](../design-doc.md)
- [Modelo de amenazas](../threat-model.md)
