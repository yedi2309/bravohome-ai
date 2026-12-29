# ADR-020: IA local primero (Ollama) y Gemini como respaldo

- **Fecha:** 2026-12-22
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

La IA de BravoHome (ADR-007 y ADR-015) depende de Gemini y Cloud Vision. El flujo foto → ficha llama primero a Cloud Vision, que no acepta las claves de AI Studio (`AQ.…`): sin una clave clásica de Google Cloud con facturación, la identificación por foto devuelve `502`. Además, cada foto del inventario sale hacia un tercero.

La variante Local-AI (rama `Local-AI`) ya tiene un `OllamaEnricher` probado con `gemma4:e2b`, pero sustituye a Gemini en lugar de combinarse con él.

## Opciones Consideradas

1. **Elegir un único proveedor** (`AI_PROVIDER=gemini|ollama`), como en la variante Local-AI.
2. **Cadena de proveedores**: el modelo local primero y Gemini + Vision si el local no responde o no reconoce el producto.
3. **Gemini multimodal sin Cloud Vision**: resuelve la clave, pero las fotos siguen saliendo de la máquina.

## Decisión

Opción 2.

1. **`ChainEnricher`** (`adapters/outbound/ai/chain.go`) implementa `out.AIEnricher` probando los eslabones habilitados en orden. Se queda con la primera respuesta válida. Si se cancela la petición, se detiene. Si todos fallan, devuelve `ErrNoMatch` (422) cuando algún eslabón respondió sin reconocer el producto y, si no, el último error (`ErrUpstream`, 502).
2. **Configuración.** `BRAVOHOME_AI_OLLAMA_URL` vacía (por defecto) mantiene el comportamiento anterior: solo Gemini. Con URL, la cadena es Ollama → Gemini. `BRAVOHOME_AI_OLLAMA_MODEL` (`gemma4:e2b`) y `BRAVOHOME_AI_OLLAMA_TIMEOUT` (60 s, más corto que el de Gemini para que el respaldo llegue a tiempo dentro del plazo de 4 min de la ruta).
3. **Mismo adaptador local** que la variante Local-AI: salida JSON con esquema, `parseProduct`, texto de usuario delimitado y sin precio, URLs ni fuentes, que un modelo sin Internet inventaría.
4. **Guardia de red `ai-local`**: Ollama lo fija el operador y vive en loopback, en la LAN o en `host.docker.internal`, así que admite redes privadas pero sigue bloqueando los metadatos cloud y audita los bloqueos.
5. **Docker Compose**: `extra_hosts: host.docker.internal:host-gateway` para llegar al Ollama del anfitrión también en Linux.

## Consecuencias

### Positivas

- La identificación por foto funciona sin claves de Google Cloud y las fotos no salen de la máquina cuando el modelo local las reconoce.
- Sin `AI_OLLAMA_URL` nada cambia; los casos de uso no se tocan.

### Negativas / Inconvenientes

- Cuando responde el modelo local, la ficha no trae precio, fuentes ni foto de catálogo, y un modelo de 4 B se equivoca más que Gemini con búsqueda.
- Si Ollama está caído pero acepta conexiones, el respaldo tarda hasta `AI_OLLAMA_TIMEOUT` en llegar.
- En CPU, cada identificación local tarda unos 5-20 s (medido: 5-9 s con `gemma4:e2b`).

## Referencias

- [ADR-007](007-ia-gemini-vision-y-sidecar.md), [ADR-015](015-etiquetas-e-integraciones-externas.md), [ADR-018](018-sidecar-docker-y-devsecops.md)
- Variante Local-AI: `OllamaEnricher` e imagen todo-en-uno (rama `Local-AI`).
