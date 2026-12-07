# ADR-009: Identificadores UUID y TenantID Implementados en el Dominio

- **Fecha:** 2026-12-07
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

Todas las entidades usan UUID como clave primaria. La regla de dependencias ([ADR-002](002-clean-architecture.md)) prohíbe que `internal/domain` importe librerías de terceros, incluida `github.com/google/uuid`. Además, el aislamiento entre colecciones (OWASP API1 BOLA) depende de que nunca se pase por error el ID de otra entidad donde se espera el de una colección.

## Opciones Consideradas

1. **Opción A:** Tipo `vo.ID` propio (`[16]byte`, UUID v4 con `crypto/rand`) y un tipo distinto `vo.TenantID` que no acepta el valor cero.
2. **Opción B:** Usar `google/uuid` en el dominio como excepción a la regla.
3. **Opción C:** Usar `string` para los identificadores.

## Decisión

Se elige la **Opción A**.

## Justificación

- Generar y formatear un UUID v4 son unas 60 líneas con la librería estándar; no justifica romper la regla de dependencias.
- `[16]byte` es comparable, sirve como clave de mapa y no admite formatos inválidos, a diferencia de `string`.
- `TenantID` como tipo propio hace que el compilador rechace pasar un `vo.ID` cualquiera a un repositorio. Su constructor rechaza el cero, y los repositorios deben rechazar un `TenantID` sin inicializar.
- Los adaptadores convierten a `uuid.UUID` de Ent con una conversión directa entre arrays de 16 bytes, sin coste.

## Consecuencias

### Positivas

- Dominio sin dependencias externas, verificado por el test de arquitectura.
- Errores de aislamiento entre colecciones detectados en compilación.

### Negativas / Inconvenientes

- Código propio que mantener y probar (cubierto por tests de formato, versión y variante RFC 9562).
- Conversiones explícitas en los adaptadores de persistencia.

## Referencias

- `backend/internal/domain/vo/id.go`, `backend/internal/domain/vo/tenant.go`
