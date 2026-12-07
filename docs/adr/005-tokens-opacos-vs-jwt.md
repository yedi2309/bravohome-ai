# ADR-005: Tokens Opacos con Estado en Lugar de JWT

- **Fecha:** 2026-12-07
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

La plantilla del TFM propone autenticación con JWT (RF-01 de su ejemplo). BravoHome necesita revocar sesiones de inmediato: cerrar todas las sesiones, cambiar o restablecer contraseña, expulsar a un miembro. También ofrece API keys de larga duración para integraciones, y un token de rol limitado para descargar adjuntos.

## Opciones Consideradas

1. **Opción A:** Tokens opacos aleatorios, guardados como hash SHA-256 en base de datos, con roles asociados.
2. **Opción B:** JWT firmados sin estado, con caducidad corta y refresh token.
3. **Opción C:** JWT con lista negra de revocación en base de datos.

## Decisión

Se elige la **Opción A**:

- **Sesiones.** Token aleatorio; en base de datos solo se guarda su SHA-256 (`auth_tokens`). Cada login crea dos tokens: rol `user` y rol `attachments`. TTL de 7 días, o 28 con "mantener sesión".
- **Transporte.** Cookie `bh.auth.token` con `HttpOnly`, `Secure` y `SameSite=Lax`, o cabecera `Authorization: Bearer`.
- **API keys.** Formato `bh_…`, almacenadas con HMAC-SHA256 y un pepper de servidor de al menos 32 bytes. Solo se aceptan en `Authorization: Bearer`.
- **Query string.** `?access_token=` solo se acepta para tokens de rol `attachments` y para el WebSocket.

## Justificación

- Revocación inmediata y verificable (NIST SP 800-63B, OWASP ASVS V3), sin esperar a que caduque un JWT.
- Un token robado de la base de datos no sirve, porque solo se guarda su hash. Las API keys requieren además el pepper (MITRE T1552).
- La opción C mantiene estado igualmente y añade la complejidad de la firma y la gestión de claves.
- El rol `attachments` limita el daño si un enlace de imagen con token se filtra por `Referer` (MITRE T1550.001).

## Consecuencias

### Positivas

- `logout/all`, cambio de contraseña y expulsión de miembros invalidan sesiones al instante.
- Superficie criptográfica mínima: hashing y HMAC, sin gestión de claves de firma.

### Negativas / Inconvenientes

- Una consulta a base de datos por petición autenticada (mitigable con índice sobre `token`).
- Las historias de usuario de la plantilla se adaptan: el registro responde `204` sin token y la sesión se obtiene con login.
- Rotar el pepper invalida todas las API keys.

## Referencias

- [Documento de diseño, secuencia 1 y sección 4.2](../design-doc.md)
- [Modelo de amenazas](../threat-model.md)
