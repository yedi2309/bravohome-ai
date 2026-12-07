# ADR-004: Soporte Dual SQLite3 y PostgreSQL

- **Fecha:** 2026-12-07
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

La mayoría de instalaciones son domésticas y de un solo nodo, donde una base de datos externa es una carga. Otras instalaciones necesitan alta disponibilidad, backups gestionados o varias réplicas del servicio.

## Opciones Consideradas

1. **Opción A:** SQLite3 por defecto y PostgreSQL opcional, con migraciones equivalentes para ambos.
2. **Opción B:** Solo PostgreSQL.
3. **Opción C:** Solo SQLite3.

## Decisión

Se elige la **Opción A**, con `BRAVOHOME_DATABASE_DRIVER=sqlite3|postgres`:

- **SQLite3** mediante `modernc.org/sqlite` (puro Go, sin CGO), modo WAL, claves foráneas activas y la función escalar `bh_fold` para búsquedas sin acentos.
- **PostgreSQL** mediante `pgx/v5`, con `ssl_mode=require` por defecto.
- **Esquema** definido con Ent; **migraciones** con Goose en `migrations/sqlite3` y `migrations/postgres`, funcionalmente idénticas.

## Justificación

- SQLite elimina dependencias para el caso más común y mantiene el binario estático.
- PostgreSQL cubre despliegues serios sin cambiar el código de negocio, gracias a los puertos de repositorio ([ADR-002](002-clean-architecture.md)).
- Goose permite migraciones SQL revisables, en lugar de migraciones automáticas opacas.

## Consecuencias

### Positivas

- Instalación trivial por defecto y camino de escalado claro.
- Los tests de integración se ejecutan contra ambos motores.

### Negativas / Inconvenientes

- Cada cambio de esquema requiere dos migraciones y tests en ambos motores.
- Diferencias de dialecto (CTE, tipos de fecha, plegado de acentos) que hay que encapsular en los adaptadores.
- SQLite serializa escrituras, así que el frontend ejecuta las acciones masivas de forma secuencial.

## Referencias

- [Documento de diseño, secciones 1.1 y 3.2](../design-doc.md)
