# ADR-010: Catálogo de 14 Repositorios y su Alcance Multi-Tenant

- **Fecha:** 2026-12-07
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

La especificación exige 14 adaptadores de repositorio y que todo repositorio reciba el `tenantID` de la colección. Sin embargo, las cuentas y sus credenciales no pertenecen a una colección: un usuario es miembro de varias y sus sesiones y API keys valen en todas. El modelo tiene además 19 esquemas, más que repositorios.

## Opciones Consideradas

1. **Opción A:** Agrupar por agregado en 14 repositorios. Los de datos de colección exigen `vo.TenantID`; los de identidad están ligados al usuario y lo documentan.
2. **Opción B:** Un repositorio por esquema (19), todos con `tenantID`.
3. **Opción C:** Exigir `tenantID` también en usuarios y credenciales, duplicando sesiones por colección.

## Decisión

Se elige la **Opción A**:

| Alcance | Repositorios |
|---|---|
| Usuario | `UserRepository`, `TokenRepository` (sesiones y tokens de reset), `APIKeyRepository` |
| Colección | `GroupRepository` (incluye pertenencias), `InvitationRepository`, `EntityRepository` (incluye campos y etiquetas), `EntityTypeRepository`, `TagRepository`, `TemplateRepository` (incluye campos), `AttachmentRepository`, `MaintenanceRepository`, `NotifierRepository`, `ExportRepository`, `LabelTemplateRepository` |

**Excepciones explícitas dentro de los de colección:**

- `InvitationRepository.FindByHash` busca sin tenant, porque el token identifica la colección.
- `MaintenanceRepository.DueOn` y `ExportRepository.Purgeable` recorren todas las colecciones para las tareas programadas, y devuelven cada resultado con su colección.

## Justificación

- Los agregados (entidad con sus campos, plantilla con sus campos, colección con sus miembros) se guardan juntos en una transacción.
- La opción C haría que cambiar de colección exigiera otro login, contra la especificación (`X-Tenant`).
- Las excepciones son pocas, están nombradas y solo las usan el scheduler y la aceptación de invitaciones.

## Consecuencias

### Positivas

- La firma del puerto deja claro qué consultas están aisladas por colección.
- Los tests de integración pueden verificar sistemáticamente que todo método con `TenantID` filtra por `group_id`.

### Negativas / Inconvenientes

- Las tres excepciones necesitan revisión de seguridad específica y tests propios.

## Referencias

- `backend/internal/application/ports/out/repositories.go`
- [Modelo de amenazas, T-06](../threat-model.md)
