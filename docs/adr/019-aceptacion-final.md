# ADR-019: Aceptación final y gates de verificación

- **Fecha:** 2026-12-08
- **Estado:** Aceptado
- **Decisores:** @yedi2309

## Contexto

La Fase 10 recorre la checklist de la sección 9.10 de la especificación: Clean Architecture, build y runtime, calidad funcional, seguridad, UI Liquid Glass y DevSecOps. También exige que cada requisito "Must" de [user-stories.md](../user-stories.md) enlace con al menos un test.

Al empezar, cuatro requisitos "Must" seguían a medias (RF-04, RNF-02, RNF-09, RNF-13) y el CI de GitHub fallaba en todas las ramas por motivos ajenos al código: un tag de acción inexistente, una dependencia de herramienta que ya no compilaba, `pnpm audit` y Semgrep.

## Opciones Consideradas

1. **Cobertura de los casos de uso** (74 % al empezar). Casi todo lo que faltaba eran ramas `if err != nil { return err }` tras llamadas a repositorios: (a) dobles para los 14 repositorios; (b) inyección de fallos en el driver SQL; (c) aceptar la cifra.
2. **BOLA en "todos los recursos":** (a) ampliar la lista manual de rutas; (b) recorrer el router real con `chi.Walk`.
3. **Trazabilidad:** (a) tabla en la documentación; (b) tabla más un test que la valida.

## Decisión

Opciones **1b**, **2b** y **3b**.

### Verificación

1. **Inyección de fallos** (`integration/faults_test.go`). Un `driver.Connector` envuelve SQLite y hace fallar la operación N-ésima (BEGIN, consulta o escritura). Dos escenarios, uno de colección (unas 875 operaciones) y otro de identidad (unas 180), se repiten fallando cada operación por turno, en 8 shards paralelos (unos 30 s). Se exige que el primer efecto visible sea un `500` con el cuerpo genérico, que ninguna respuesta contenga el texto del error de la base de datos (CWE-209), que no haya pánicos y que la colección siga utilizable después. Con `-short` se omite.
2. **Barrido BOLA** (`integration/bola_test.go`). Recorre con `chi.Walk` todas las rutas con parámetros (45 operaciones) y las llama como otro usuario, con cuerpos válidos y los IDs de los recursos ajenos. Se acepta `403`/`404`, o un rechazo idéntico al que produce un ID inexistente (así no hay oráculo de existencia). Después se comprueba que los datos ajenos siguen intactos. Si una ruta nueva con parámetros no está en el mapa del test, el test falla. `POST /groups/invitations/{token}` queda excluida porque el token secreto es la forma legítima de entrar en otra colección. `GET /assets/{id}` resuelve el Asset ID en la colección del que llama, y el test comprueba que no devuelve la entidad ajena.
3. **Trazabilidad** ([traceability.md](../traceability.md)). `archtest/traceability_test.go` falla si un "Must" no tiene fila o si una referencia `ruta::Test` no existe. Los criterios que solo se pueden verificar con imágenes Docker enlazan con su job de CI.
4. **Liquid Glass medido** (`tests/e2e/specs/liquid-glass.spec.ts`). Escritorio y Pixel 7, en Light y Dark Glass, con estilos computados. Comprueba el mesh-gradient, `blur(24px) saturate(180%)`, el borde de 1px y el brillo especular, squircles de 24 a 32 px, el dock fijo en píldora con la cápsula activa `glass-selected`, el texto `#111111`/`#FFFFFF`, la curva `cubic-bezier(0.22, 1, 0.36, 1)` con `scale(1.02)` al pasar el puntero, el tema ya aplicado antes de crear el `<body>` (sin FOUC) y el cambio instantáneo con el conmutador.
5. **Cobertura de RNF-13.** Se mide sobre dominio y casos de uso con toda la suite (`-coverpkg`), porque los casos de uso se prueban sobre todo a través de la pila HTTP. `task go:cover:core` falla por debajo del 85 %.

### Defectos encontrados y corregidos

6. **Purgas con hora local en SQLite.** El scheduler pasa `time.Now()` en hora local, porque las notificaciones van a las 08:00 locales. modernc guarda las fechas como texto y `expires_at < ?` compara cadenas. En UTC+1, las sesiones, los tokens de restablecimiento, las invitaciones y los backups se purgaban hasta una hora antes de caducar. Ahora los repositorios normalizan a UTC antes de comparar. Hay un test de regresión con UTC+14 contra ambos motores.
7. **CSP e import maps.** Nuxt 4.7 genera `<script type="importmap">` en línea y Chrome exige que `script-src` lo autorice. Sin el hash, la SPA quedaba en blanco. Lo detectaron los E2E tras actualizar Nuxt. `InlineScriptHashes` ahora incluye los import maps.
8. **Fallos silenciosos en `forgot-password`.** La respuesta sigue siendo siempre `204` (sin enumeración), pero un fallo al emitir el token o al enviar el correo se registra como `auth.password.reset` con `outcome=failure` y un motivo (`issue_failed`, `mail_failed`), sin el email.
9. **Generación de Ent no reproducible.** `go run -mod=mod entgo.io/ent/cmd/ent` resolvía en cada ejecución las dependencias del CLI a su última versión, y hoy traía un `uax29` incompatible con `displaywidth` v0.6.2. El CLI pasa a ser una directiva `tool` de `go.mod` (`go tool ent`), con todo el árbol en `go.sum`. El código generado no cambia.

### Dependencias y cadena de suministro

10. **Frontend.** Nuxt pasa de 4.4.7 a 4.7.1, Vue de 3.5.43 a 3.5.47 y Vitest de 3 a 4 (deja de depender de `tinypool`, que tenía 2 CRITICAL). Se añaden overrides de pnpm para `tar` (`^8.1.5`, que llega vía `nitropack → @vercel/nft → node-pre-gyp`), `glob` y `minimatch`. `pnpm audit` queda en 0 HIGH/CRITICAL y 2 moderadas de `glob` (ruta de build de `workbox-build`).
11. **Acciones de GitHub fijadas por SHA** con la versión en comentario, que Dependabot sigue actualizando. Syft se instala con `anchore/sbom-action/download-syft` en lugar de `curl | sh`. `trivy-action` usaba un tag sin la `v`, que no existe.
12. **Edad mínima de las versiones.** Dependabot espera 7 días (`cooldown`). En `.npmrc` se fija `min-release-age=7` para npm. pnpm 10.28 no tiene un equivalente utilizable: con `minimum-release-age` aborta (`ERR_PNPM_NO_MATURE_MATCHING_VERSION`) en lugar de elegir una versión anterior, así que la protección efectiva para pnpm es el cooldown de Dependabot.
13. **Imagen del sidecar sin npm.** El npm que trae `node:22-alpine` concentraba todas las vulnerabilidades HIGH/CRITICAL de Trivy (34 HIGH y 1 CRITICAL). El sidecar no tiene dependencias, así que la imagen final elimina npm, corepack y yarn y queda sin hallazgos.
14. **Inyección de fallos con `-race`.** En CI (2 CPU) el barrido completo superaba el límite de 10 minutos de `go test`. Con el detector de carreras se prueba 1 de cada 8 operaciones (`faultStride`); el barrido completo corre sin `-race`. El paso de tests de CI tiene `-timeout 20m`.
15. **Semgrep** pasa de 65 hallazgos a 0. Se corrigen los reales (puntos 11 y 12) y se suprimen con `nosemgrep` y su motivo los que no lo son: cookies cuyo `Secure` depende de HTTPS y las dos que la SPA debe leer (ADR-012), redirecciones a rutas relativas fijas, `math/rand` en datos de prueba y la imagen `standard`, que se ejecuta como root a propósito (las variantes sin root son `rootless` y `hardened`, y esta última es la que usa `docker-compose.yml`).

## Consecuencias

- **Positivas:** los fallos de infraestructura se prueban de forma sistemática y no solo los caminos felices. Una ruta nueva no puede escapar del barrido BOLA ni un requisito "Must" quedarse sin test. La checklist Liquid Glass tiene una verificación reproducible.
- **Negativas:** los tests de inyección de fallos suman unos 30 s (más con `-race`). Las anotaciones `nosemgrep` hay que revisarlas si cambia el código anotado.
- **Verificado después:** con Docker disponible, Trivy (0 HIGH/CRITICAL), Syft y el smoke test de la imagen hardened pasan en local, y el CI completo pasa en el PR #13, incluidos `-race` y OWASP ZAP.
- **Pendiente:** la edad mínima en pnpm, a la espera de que pnpm elija versiones maduras en lugar de abortar. La firma Cosign se valida en el primer push a `main`.
