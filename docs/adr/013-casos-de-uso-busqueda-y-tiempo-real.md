# ADR-013: Casos de uso core, búsqueda y tiempo real

- **Fecha:** 2026-12-08
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

La Fase 4 implementa los casos de uso de entidades, colecciones, taxonomía y mantenimiento, el bus de eventos, los dos motores de búsqueda del [ADR-006](006-busqueda-dual-sql-meilisearch.md) y el hub WebSocket. Varias piezas exigían decisiones que la especificación no fija.

## Decisiones

1. **Puerto `StatisticsRepository`.** Los agregados de `GET /groups/statistics*` van en un puerto de solo lectura nuevo, separado de los 14 repositorios de escritura del [ADR-010](010-repositorios-y-alcance-multi-tenant.md). Filtra por colección igual que el resto y está incluido en `isolation_test.go`. El valor por ubicación usa la ubicación efectiva (`entity.ResolveLocation`), la misma regla que el resto de la aplicación.
2. **`EntityRepository.TagIDsByEntity`.** Los listados cargan las etiquetas de toda la página en una consulta, en lugar de una por entidad.
3. **`CollectionDeps`.** Los casos de uso de entidades, taxonomía y mantenimiento comparten un agregado de puertos, igual que `IdentityDeps` en la Fase 3. `GroupUseCase` reutiliza `IdentityDeps` porque crea colecciones personales y reasigna la colección por defecto de los miembros.
4. **Bus de eventos sin bloqueo.** `EventBus` usa un canal con buffer de 100 y un único despachador. Si el buffer está lleno, el evento se descarta y se cuenta: los eventos solo provocan refrescos y reindexados que el siguiente evento vuelve a disparar, así que no deben frenar una escritura. El pánico de un suscriptor no detiene el bus.
5. **Búsqueda SQL.** `DatabaseSearchAdapter` divide el texto en palabras (máximo 10) y exige que cada una aparezca, con `LIKE` sobre `bh_fold`, en algún campo de texto o en un campo personalizado. Los comodines `%` y `_` del usuario se escapan y todos los valores van como parámetros numerados (`?n` en SQLite, `$n` en PostgreSQL).
6. **Meilisearch sin SDK.** El adaptador usa la API REST con `net/http`: son cinco llamadas y así se evita una dependencia más en la cadena de suministro. Política: `https` obligatorio salvo loopback o red privada, sin seguir redirecciones (la API key no sale del host configurado), cada documento lleva `group_id` y toda búsqueda filtra por él. El reindexado sube todos los documentos con una revisión nueva y borra los de revisiones anteriores. La primera búsqueda de una colección tras arrancar la indexa, así que no hace falta un indexado global al inicio.
7. **WebSocket.** Melody desactiva por defecto la comprobación de origen de gorilla. El hub la restaura (`SameOrigin`) para impedir *Cross-Site WebSocket Hijacking* con la cookie de sesión. Los mensajes entrantes se ignoran (máximo 512 bytes) y un evento con `UserID` solo llega a las sesiones de ese usuario.
8. **Errores HTTP.** Un UUID mal formado en la ruta es un `400` del parámetro. Un registro de otra colección es `404`, igual que uno inexistente. Una referencia a otra colección dentro del cuerpo (`parentId`, `tagIds`, `entityTypeId`) es un `400` del campo. Un servicio no configurado (`ErrFeatureUnavailable`) es un `503`.
9. **Alcance aplazado.** Los notifiers tienen caso de uso pero sus rutas, el envío Shoutrrr y el scheduler llegan en la Fase 5, junto con adjuntos, CSV y backups. `imageId` y `thumbnailId` se rellenan en el detalle de una entidad; en los listados llegarán con los adjuntos.

## Consecuencias

### Positivas

- Las reglas de jerarquía, etiquetas y tipos se comprueban en el caso de uso contra los datos reales, y el repositorio vuelve a comprobar las referencias dentro de la colección (defensa en profundidad).
- Los tests de integración cubren BOLA en entidades, etiquetas, tipos, mantenimiento, búsqueda, estadísticas y WebSocket.

### Negativas / Inconvenientes

- La ubicación efectiva de los listados carga la jerarquía completa de la colección en memoria. Es suficiente para un inventario doméstico; para colecciones muy grandes habría que calcularla con un CTE.
- Un evento descartado por buffer lleno retrasa un refresco hasta la siguiente mutación.

## Referencias

- [ADR-006](006-busqueda-dual-sql-meilisearch.md), [ADR-010](010-repositorios-y-alcance-multi-tenant.md), [ADR-012](012-autenticacion-y-middleware.md)
