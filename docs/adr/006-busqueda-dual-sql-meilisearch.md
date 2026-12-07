# ADR-006: Búsqueda Dual — SQL Nativo y Meilisearch

- **Fecha:** 2026-12-07
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

La búsqueda debe funcionar sin servicios externos en instalaciones pequeñas, ser insensible a acentos y tolerar inventarios de decenas de miles de entidades con búsqueda difusa en instalaciones grandes.

## Opciones Consideradas

1. **Opción A:** Puerto `SearchEngine` con dos adaptadores intercambiables: SQL nativo y Meilisearch.
2. **Opción B:** Solo búsqueda SQL (`LIKE` y funciones de plegado).
3. **Opción C:** Meilisearch obligatorio.

## Decisión

Se elige la **Opción A**, seleccionable con `BRAVOHOME_SEARCH_DRIVER=database|meilisearch`.

- **`DatabaseSearchAdapter`.** Usa `bh_fold` en SQLite y funciones equivalentes en PostgreSQL. Soporta `#123` para buscar por Asset ID.
- **`MeilisearchAdapter`.** Escucha los eventos `entity.mutation` del bus y reindexa la colección con un debounce de 2 segundos, podando documentos obsoletos. Exige HTTPS si el host no es local ni de red privada.

## Justificación

- Sin dependencias por defecto y con mejor relevancia cuando se necesita.
- El puerto mantiene los casos de uso independientes del motor ([ADR-002](002-clean-architecture.md)).
- El debounce evita reindexados masivos durante importaciones o acciones en lote.
- Cada documento indexado lleva el `group_id`, y toda consulta filtra por él para preservar el aislamiento entre colecciones.

## Consecuencias

### Positivas

- Escalado progresivo sin cambiar código.
- Tests compartidos de contrato para ambos adaptadores.

### Negativas / Inconvenientes

- Consistencia eventual en Meilisearch, con un retraso de unos 2 segundos.
- Dos implementaciones que mantener alineadas en filtros y ordenación.

## Referencias

- [Documento de diseño, secuencia 4](../design-doc.md)
