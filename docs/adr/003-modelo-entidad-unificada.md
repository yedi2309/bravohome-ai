# ADR-003: Modelo de Entidad Unificada para Artículos y Ubicaciones

- **Fecha:** 2026-12-07
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

En un inventario doméstico la frontera entre artículo y ubicación es difusa. Una caja de herramientas es un artículo y también contiene otros artículos. Una estantería puede convertirse en ubicación. Los usuarios necesitan mover, convertir, etiquetar e imprimir ambos tipos de la misma forma.

## Opciones Consideradas

1. **Opción A:** Una sola tabla `entities` diferenciada por `entity_types.is_location`.
2. **Opción B:** Tablas separadas `items` y `locations` con relaciones cruzadas.
3. **Opción C:** Herencia de tablas (una tabla base y dos tablas hijas).

## Decisión

Se elige la **Opción A**. Artículos y ubicaciones se guardan en `entities`. El tipo de entidad (`EntityType`) indica si es ubicación. Cada entidad tiene dos autorreferencias opcionales: `parent` (jerarquía) y `location` (override de ubicación).

## Justificación

- La conversión entre artículo y ubicación es un cambio de tipo, sin migrar filas ni reescribir relaciones.
- Adjuntos, etiquetas, campos personalizados, mantenimiento, Asset IDs e impresión de etiquetas se implementan una sola vez.
- El árbol de ubicaciones se obtiene con un único CTE recursivo.
- Las opciones B y C duplican lógica y complican las consultas jerárquicas mixtas.

**Invariantes asociadas:**

- `location_id` solo puede fijarse cuando `parent_id` apunta a un artículo. Si el padre es una ubicación o no hay padre, la ubicación se deriva del padre.
- Con `sync_child_entity_locations = true`, al actualizar el padre se limpia el override de los hijos directos.
- Un `EntityType` con entidades no se puede borrar (`OnDelete: Restrict`).
- La jerarquía no admite ciclos.

## Consecuencias

### Positivas

- Modelo flexible y menos código duplicado.
- Búsqueda y filtrado uniformes (`isLocation`, `entityTypeIds`).

### Negativas / Inconvenientes

- Columnas que solo tienen sentido en artículos (compra, venta, garantía) quedan vacías en ubicaciones.
- Las invariantes de ubicación viven en el dominio y no en restricciones SQL, por lo que necesitan tests exhaustivos.

## Referencias

- [Documento de diseño, secciones 2.4 y 3.2](../design-doc.md)
