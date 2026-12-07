# ADR-012: Decisiones de Autenticación, Middleware y Guardia SSRF

- **Fecha:** 2026-12-07
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

La Fase 3 implementa la configuración, el adaptador de seguridad (Argon2id, tokens opacos, HMAC de API keys, OIDC PKCE, guardia SSRF y sanitizador SVG), la auditoría, los casos de uso de identidad y el middleware HTTP ([ADR-005](005-tokens-opacos-vs-jwt.md)). La especificación (secciones 4.2, 7.1 y 8) fija los controles, pero deja abiertos varios detalles que afectan a la seguridad.

## Decisiones

### 1. Registro de un email existente: `409` genérico

HU-01 pide rechazar el registro "sin revelar datos de la cuenta existente". Se responde `409 {"error":"conflict"}` sin ningún dato de la cuenta. Un `204` silencioso evitaría por completo la enumeración, pero dejaría al usuario sin saber por qué no puede entrar. El riesgo residual (saber que un email está registrado) se limita con `registerLimiter` (5/min por IP). El login y `forgot-password` sí son indistinguibles.

### 2. Igualación temporal en login

Con un email inexistente, inválido o sin contraseña local se ejecuta `DummyVerify`: una verificación Argon2id completa contra un hash ficticio con los mismos parámetros. Todas las ramas devuelven el mismo `401`. `forgot-password` envía el correo en segundo plano, para que la respuesta no tarde más cuando la cuenta existe.

### 3. API keys: solo `Authorization: Bearer` y sin acuñar otras claves

`mwAuthToken` rechaza cualquier valor con prefijo `bh_` que llegue por cookie, subprotocolo WebSocket o query. Además, una petición autenticada con API key no puede crear API keys ni hacer logout o refresh. Así, una clave robada no permite crear credenciales persistentes (MITRE T1098).

### 4. Token de adjuntos no emparejado con la sesión

Login crea dos tokens, `user` y `attachments`, con el mismo TTL. El esquema no los enlaza, así que `logout` revoca solo el token `user`. El token de adjuntos sigue siendo válido hasta caducar o hasta `logout/all`, que revoca todas las sesiones. Es un riesgo aceptado: ese token solo permite descargar adjuntos de las colecciones del usuario. Si hiciera falta, una migración futura añadiría `parent_token_id`.

### 5. Defensa CSRF además de `SameSite=Lax`

Con autenticación por cookie, los métodos que modifican (`POST`, `PUT`, `PATCH`, `DELETE`) exigen que `Origin` (o `Referer`) coincida con el host. Sin esas cabeceras, como en clientes que no son navegadores, se acepta. Las API keys y los bearer no usan cookies y no se ven afectados.

### 6. IP de cliente detrás de proxy

Solo con `BRAVOHOME_OPTIONS_TRUST_PROXY=true` se leen `X-Forwarded-For` y `X-Forwarded-Proto`. Se toma la entrada **más a la derecha** de `X-Forwarded-For`, la que añade el proxy, porque las anteriores las controla el cliente y permitirían esquivar los limitadores. La cookie `Secure` y HSTS dependen de que la petición llegue por HTTPS, directa o a través del proxy.

### 7. `authLimiter` basado en fallos

El limitador cuenta respuestas `4xx` (salvo `429`) por `IP|ruta`. Al llegar a 5 en un minuto bloquea con backoff exponencial (10 s, 20 s, 40 s... hasta 5 min) y responde `429` con `Retry-After`. Un éxito reinicia el contador. Con más de 100.000 claves se purgan las inactivas, para que IPs falsas no agoten la memoria.

### 8. OIDC: vinculación solo con `email_verified`

La cuenta se busca por `(issuer, subject)`. Si no existe y hay una cuenta local con el mismo email, solo se vincula si el IdP afirma `email_verified`; si no, `409`. Esto evita apropiarse de una cuenta local registrando el mismo email en un IdP. Si no existe ninguna cuenta, se crea con su colección personal, con independencia de `ALLOW_REGISTRATION`: el control de acceso lo hace el IdP con `allowed_groups`. El descubrimiento es perezoso, para que un IdP caído no impida arrancar. OIDC exige `BRAVOHOME_OPTIONS_HOSTNAME` para construir la URL de callback.

### 9. Guardia SSRF: comprobación en el `dial`

`publicOnlyDialer` valida la IP ya resuelta en `net.Dialer.Control`, justo antes de conectar. Así, un cambio de DNS entre la validación previa y la conexión (DNS rebinding) no la esquiva. Se evalúa también la IPv4 embebida en prefijos NAT64 (RFC 6052, todas las longitudes) y 6to4 (`2002::/16`), y los metadatos cloud no pueden incluirse en `ALLOW_NETS`. El cliente guardado no usa el proxy del entorno, que evitaría la comprobación, y la `RedirectGuard` revalida cada redirección (máximo 5).

### 10. Sanitizador SVG por lista blanca

Se reescribe el SVG desde un tokenizador XML con una lista de elementos y atributos permitidos. Se rechaza cualquier DTD (XXE y "billion laughs") y se eliminan scripts, `foreignObject`, `style`, animaciones, `on*` y URIs externas o `javascript:`. Solo se admiten `href="#id"` y `data:image/(png|jpeg|gif|webp)`. La salida es idempotente; lo comprueba un fuzz test.

### 11. Auditoría con redacción defensiva

`SecurityAuditLogger` descarta las claves de `Detail` cuyo nombre sugiere un secreto o PII (`token`, `password`, `email`, `key`...), aunque el llamante las envíe por error. También trunca los valores y elimina caracteres de control (CWE-117).

## Consecuencias

### Positivas

- Los cuatro gates de la Fase 3 tienen tests automáticos: API key por cookie o query rechazada, SSRF a `169.254.169.254` y `64:ff9b::` bloqueado, `429` con `Retry-After`, y arranque bloqueado con un pepper de menos de 32 bytes.
- Las fases siguientes montan sus rutas con `httpapi.Chains` (`userMW`, `ownerMW`, `assetMW`, `WS`) y heredan la misma protección.

### Negativas

- El token de adjuntos sobrevive a un `logout` simple (decisión 4).
- El registro revela si un email ya existe (decisión 1), mitigado por el limitador.

## Alternativas consideradas

- **Contador de fallos en base de datos:** sobreviviría a reinicios y a varias réplicas, pero añade escrituras en cada intento. BravoHome se despliega como binario único; se revisará si se admite escalado horizontal.
- **Token CSRF sincronizado:** innecesario con `SameSite=Lax`, JSON obligatorio y comprobación de `Origin`.
