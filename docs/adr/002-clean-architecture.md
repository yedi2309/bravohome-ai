# ADR-002: Clean Architecture con Puertos y Adaptadores

- **Fecha:** 2026-12-07
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

BravoHome integra muchas tecnologías intercambiables: dos bases de datos, dos motores de búsqueda, cinco backends de almacenamiento, varios brokers PubSub, proveedores de IA, OIDC y notificaciones. Las reglas de negocio (override de ubicación, profundidad de etiquetas, aislamiento por colección) deben ser estables aunque cambie la infraestructura y deben poder probarse sin ella.

## Opciones Consideradas

1. **Opción A:** Clean Architecture con puertos y adaptadores (hexagonal) en cuatro capas.
2. **Opción B:** Arquitectura en capas clásica (handlers, servicios, repositorios) usando los modelos de Ent en todas las capas.
3. **Opción C:** Organización por funcionalidad (vertical slices) sin separación explícita de infraestructura.

## Decisión

Se elige la **Opción A**, aplicada tanto al backend como al frontend:

- **Dominio** (`internal/domain`): entidades, value objects e invariantes; solo librería estándar.
- **Aplicación** (`internal/application`): casos de uso, DTOs y puertos de entrada y salida, incluido `UnitOfWork`.
- **Adaptadores** (`internal/adapters`): HTTP, WebSocket, CLI y workers de entrada; Ent, búsqueda, almacenamiento, IA y seguridad de salida.
- **Infraestructura y composición** (`internal/infrastructure`, `cmd/bravohome`): configuración, telemetría y cableado de dependencias.

## Justificación

- La opción B acopla las reglas de negocio a Ent y a HTTP. Cambiar a Meilisearch o a PostgreSQL tocaría lógica de negocio.
- La opción C no impide que un handler acceda directamente a SQL, lo que dificulta garantizar el aislamiento multi-tenant (OWASP API1 BOLA).
- Con puertos, los casos de uso se prueban con fakes en memoria, de forma rápida y determinista.
- Exigir el `tenantID` en la firma de cada puerto de repositorio convierte el aislamiento entre colecciones en una propiedad del diseño.

## Consecuencias

### Positivas

- Reglas de negocio probadas sin base de datos ni red.
- Infraestructura intercambiable por configuración.
- Un test de arquitectura falla si `internal/domain` importa algo fuera de la librería estándar.

### Negativas / Inconvenientes

- Más código: mapeo entre modelos de dominio, Ent y DTOs.
- Curva de aprendizaje mayor para nuevas contribuciones.

## Referencias

- [Documento de diseño, sección 2.2](../design-doc.md)
- [AGENT.md](../../AGENT.md)
