# ADR-011: Decisiones de Implementación de la Persistencia

- **Fecha:** 2026-12-07
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

La Fase 2 implementa los 19 esquemas Ent, las migraciones Goose duales y los 14 repositorios ([ADR-004](004-sqlite-y-postgres-duales.md), [ADR-010](010-repositorios-y-alcance-multi-tenant.md)). Al implementarlos aparecieron varias decisiones que la especificación no fija o que obligan a matizarla.

## Decisiones

### 1. Migraciones generadas desde Ent y verificadas en CI

La migración inicial de cada dialecto se genera con `cmd/tools/schemadump` a partir de `ent/schema`. `TestSchemaMatchesMigrations` aplica las migraciones y pide a Ent el DDL pendiente: si no está vacío, el test falla. Así las migraciones escritas a mano no pueden desviarse del esquema, en ninguno de los dos motores.

### 2. `NO ACTION` en lugar de `RESTRICT` para tipo → entidades

La especificación pide `OnDelete: Restrict`. En SQLite y PostgreSQL, `RESTRICT` se comprueba de inmediato, de modo que borrar una colección fallaría: la cascada elimina el tipo antes que sus entidades. `NO ACTION` impide igualmente borrar un tipo en uso, pero comprueba al final de la sentencia. El repositorio devuelve `domain.ErrConflict` en ese caso.

### 3. `description` como columna anulable

Con `Default("")`, Ent genera un identificador `DefaultDescription` que choca con el predicado de la columna `default_description` de las plantillas. La columna `description` de `DetailsMixin` es opcional y anulable. Ent devuelve una cadena vacía cuando es `NULL`, así que el dominio no cambia.

### 4. Comprobación de referencias dentro de la colección

Las claves foráneas no impiden enlazar una fila con otra de distinta colección. Antes de escribir, cada repositorio comprueba que padre, ubicación, tipo, etiquetas, plantilla y entidad pertenecen al mismo `group_id`. Si no, devuelve un error de validación del campo, sin revelar si el registro existe en otra colección.

### 5. Ancestros con CTE recursivo y árbol en memoria

`Ancestors` usa `WITH RECURSIVE`, que funciona igual en ambos motores, con un límite de profundidad de 64. `Tree` carga las entidades de la colección en una sola consulta y monta el árbol en memoria aplicando los overrides de ubicación. El resultado es el mismo que con un CTE, el código es portable y el coste es una consulta.

### 6. JSON normalizado en PostgreSQL

`settings`, `canvas_data` y `sheet_layout` se guardan como `jsonb` en PostgreSQL, que normaliza espacios y orden de claves. El contenido se conserva; la sincronización de preferencias compara por significado y no byte a byte.

### 7. PostgreSQL de desarrollo sin Docker

En el equipo de desarrollo no hay contenedores Linux disponibles. `cmd/tools/devpg` arranca un PostgreSQL 16 con los binarios oficiales para Windows, en un módulo Go aparte para no añadir dependencias al binario. En CI se usa un service container `postgres:16-alpine`.

## Consecuencias

### Positivas

- Las migraciones de SQLite y PostgreSQL son verificablemente equivalentes.
- El aislamiento entre colecciones está probado en lectura, escritura, listados, agregados y referencias, en ambos motores.

### Negativas / Inconvenientes

- Cada cambio de esquema exige generar el DDL con `schemadump` para los dos dialectos.
- Las comprobaciones de referencias añaden consultas a cada escritura.

## Referencias

- `backend/internal/adapters/outbound/persistence/`
- `backend/internal/adapters/outbound/persistence/ent/repo/isolation_test.go`
