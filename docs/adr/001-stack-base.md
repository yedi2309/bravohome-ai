# ADR-001: Selección del Stack Tecnológico Base

- **Fecha:** 2026-12-07
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

BravoHome es una aplicación auto-hospedable. Debe instalarse en un NAS, una Raspberry Pi o un servidor doméstico con un esfuerzo mínimo, y funcionar también en clústeres con PostgreSQL y almacenamiento S3. Se necesita seguridad de tipos, alta testabilidad, bajo consumo de recursos y un despliegue sencillo. La interfaz debe ser una aplicación web instalable (PWA) con interacciones avanzadas: editor de etiquetas, escáner con cámara y Bluetooth.

## Opciones Consideradas

1. **Opción A:** Backend Go con SPA Nuxt/Vue embebida en el binario y sidecar Node opcional para IA.
2. **Opción B:** Node.js + TypeScript (NestJS) con frontend React/Next.js y PostgreSQL obligatorio.
3. **Opción C:** Python + FastAPI con frontend separado y MongoDB.

## Decisión

Se elige la **Opción A**: Go 1.27 para el backend, Nuxt 4 + Vue 3 en modo SPA para el frontend, embebida con `//go:embed`, y un sidecar Node 22 sin dependencias.

## Justificación

- **Un solo artefacto.** Go compila un binario estático (`CGO_ENABLED=0`) que incluye la SPA. Se despliega copiando un fichero o con una imagen distroless de pocos MB.
- **Bajo consumo.** Go arranca en milisegundos y usa poca memoria, adecuado para NAS y ARM (`linux/arm`, `linux/arm64`).
- **SQLite sin CGO.** `modernc.org/sqlite` permite una instalación sin base de datos externa, y `pgx` cubre el caso de PostgreSQL ([ADR-004](004-sqlite-y-postgres-duales.md)).
- **Tipado de extremo a extremo.** Ent genera código tipado y Swagger genera los contratos TypeScript del frontend.
- **Nuxt en modo SPA.** No requiere servidor Node en producción, aporta enrutado por ficheros, PWA e i18n, y Vue encaja con shadcn-vue y Fabric.js.
- **Sidecar Node.** Permite añadir IA a instalaciones existentes sin recompilar el binario principal ([ADR-007](007-ia-gemini-vision-y-sidecar.md)).

La opción B obliga a desplegar un runtime Node y una base de datos externa. La opción C añade un runtime Python y una base de datos documental poco adecuada para la jerarquía relacional del inventario.

## Consecuencias

### Positivas

- Despliegue mínimo e imágenes pequeñas, fáciles de endurecer.
- Rendimiento y concurrencia nativos para workers, WebSocket y búsqueda.
- Contratos API generados automáticamente, sin desincronización entre backend y frontend.

### Negativas / Inconvenientes

- Dos lenguajes (Go y TypeScript) en el mismo repositorio.
- Más tiempo de compilación al embeber la SPA.
- El sidecar añade un tercer componente que mantener, aunque sea opcional.

## Referencias

- [Documento de diseño](../design-doc.md)
- [ADR-002 Clean Architecture](002-clean-architecture.md)
