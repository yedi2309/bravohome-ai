# ADR-021: Claves de IA externa por usuario (Gemini, Anthropic, OpenAI y Cloud Vision)

- **Fecha:** 2026-12-29
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

La IA de BravoHome (ADR-007, ADR-015 y ADR-020) solo se configura con variables de entorno del servidor: una única clave de Gemini (y otra de Cloud Vision) para toda la instancia. En una instalación de prueba, como un GitHub Codespace, quien evalúa la aplicación no puede usar la IA sin editar el `.env` y reiniciar. Además, la clave del operador se gasta con las peticiones de todos los usuarios y solo hay un proveedor posible.

## Opciones Consideradas

1. **Mantener solo las variables de entorno.** Simple, pero no resuelve el problema.
2. **Claves por colección**, que introduce el propietario y usan todos los miembros.
3. **Claves por usuario**, que cada persona introduce en su perfil y solo se usan en sus propias peticiones.
4. **Varios proveedores en cadena con respaldo** frente a **un proveedor activo que elige el usuario**.

## Decisión

Opción 3, con un proveedor activo elegido por el usuario.

1. **Dominio.** `identity.AICredentials` guarda el proveedor activo (`gemini`, `anthropic`, `openai` o ninguno), una clave por proveedor, la de Cloud Vision y un modelo opcional por proveedor. `Validate` exige ASCII imprimible sin espacios (no se pueden inyectar cabeceras), máximo 512 caracteres por clave y 100 por modelo, y que el proveedor activo tenga clave.
2. **Cifrado en reposo.** Las credenciales se guardan como un único blob en `users.ai_credentials` (migración `00003`, idéntica en SQLite y PostgreSQL), cifrado con AES-256-GCM (`security.SecretBox`). La clave se deriva con HKDF-SHA256 del pepper del servidor y una etiqueta propia, así que es independiente de la del HMAC de las API keys. El blob lleva un byte de versión autenticado. Si el operador cambia el pepper, las claves guardadas no se pueden descifrar y se tratan como inexistentes: el usuario las vuelve a introducir y nada falla con un 500.
3. **API.** `GET` y `PUT /v1/users/self/ai`, en la cadena `User`. La respuesta nunca incluye las claves, solo si existen, sus últimos 4 caracteres y el modelo, y lleva `Cache-Control: no-store`. En el `PUT`, un campo ausente no cambia y `""` lo borra. Borrar la clave del proveedor activo vuelve a la IA del servidor.
4. **Elección del proveedor por petición.** `ProductUseCase` pregunta a `AIKeyResolver` por el proveedor del actor y, si tiene uno con clave, crea el adaptador con `out.AIEnricherFactory`. Si no, usa la IA del servidor, con el mismo comportamiento que antes (incluida la cadena de ADR-020).
5. **Adaptadores** (`adapters/outbound/ai`): un `LLMEnricher` común para modelos multimodales con búsqueda web (mismo prompt, `parseProduct` y búsqueda de foto con la guardia SSRF), con tres generadores:
   - **Gemini**: con clave de Cloud Vision se usa el flujo Vision + Gemini de siempre. Sin ella, Gemini recibe la foto en línea (`inlineData`), así que Cloud Vision pasa a ser opcional.
   - **Anthropic**: SDK oficial `anthropic-sdk-go`, con el cliente HTTP de la guardia SSRF. Usa la herramienta `web_search_20260318` (máximo 3 búsquedas), reanuda `pause_turn` hasta 3 veces y activa los *fallbacks* del servidor para rechazos por política. El modelo por defecto es `claude-opus-5-5`.
   - **OpenAI**: API *Responses* (`POST /v1/responses`) con la herramienta `web_search` y la foto como data URL. El modelo por defecto es `gpt-5-mini`.

   Todo error del proveedor se devuelve como `ErrUpstream` (502), sin su cuerpo, que puede contener la clave o datos del usuario.
6. **Interfaz.** Sección **Perfil → Inteligencia artificial** (`Profile/AISettingsForm.vue`). La lógica de qué campos se envían está en `domain/ai-settings.ts`, con sus tests.

## Consecuencias

### Positivas

- Quien prueba la aplicación activa la IA desde la interfaz, sin tocar el servidor.
- Cada usuario paga su propio consumo y elige el proveedor y el modelo.
- La identificación por foto funciona con una sola clave de cualquiera de los tres proveedores.

### Negativas / Inconvenientes

- El servidor guarda secretos de terceros. Se mitiga con cifrado autenticado y una clave derivada que no está en la base de datos, pero un atacante con el pepper y la base de datos podría descifrarlos.
- Cambiar el pepper invalida las claves guardadas, que hay que volver a introducir.
- Los nombres de modelo por defecto envejecen: el usuario puede cambiarlos en el formulario.
- Nueva dependencia Go (`github.com/anthropics/anthropic-sdk-go/v2`).
