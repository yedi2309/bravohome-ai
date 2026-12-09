# Matriz de Trazabilidad: Requisitos "Must" → Tests

Cada requisito con prioridad **Must** de [user-stories.md](user-stories.md) enlaza con al menos un test automatizado. Las referencias tienen la forma `ruta::NombreDelTest` (Go, Vitest, Playwright o `node:test`).

`backend/internal/archtest/traceability_test.go` lee este fichero y falla si:

- un requisito "Must" de `user-stories.md` no tiene fila aquí;
- una referencia apunta a un fichero que no existe o a un test que ese fichero no contiene.

Los criterios que solo se pueden verificar en CI (imágenes Docker, Trivy, firma) enlazan con el job de `.github/workflows/ci.yml` que los comprueba, con la forma `.github/workflows/ci.yml::nombre-del-job`.

## Requisitos funcionales

| ID | Requisito | Tests |
|---|---|---|
| RF-01 | Registro con bootstrap de la colección | `backend/internal/integration/auth_test.go::TestRegisterCreatesBootstrappedCollection`, `backend/internal/integration/auth_test.go::TestRegisterValidationAndConflict`, `backend/internal/integration/auth_test.go::TestRegisterWithInvitation`, `tests/e2e/specs/login.spec.ts::a registered user signs in, lands on /home and signs out` |
| RF-02 | Login con tokens opacos y cookies `HttpOnly` | `backend/internal/integration/auth_test.go::TestLoginSetsCookiesAndStoresHashedToken`, `backend/internal/integration/auth_test.go::TestSessionByCookieAndBearer`, `backend/internal/integration/auth_test.go::TestLogoutRefreshAndLogoutAll`, `tests/e2e/specs/login.spec.ts::wrong credentials show a generic error and stay on the login page` |
| RF-04 | Recuperación y restablecimiento de contraseña | `backend/internal/integration/auth_test.go::TestForgotAndResetPassword`, `backend/internal/integration/scheduled_test.go::TestOfflineResetLinkForCLI`, `backend/internal/integration/scheduled_test.go::TestForgotPasswordFailuresAreAudited`, `backend/internal/adapters/outbound/notify/smtp_send_test.go::TestSMTPMailerSendsOverLoopbackRelay` |
| RF-05 | API keys, idioma, tema y preferencias | `backend/internal/integration/auth_test.go::TestAPIKeyOnlyAcceptedAsBearer`, `backend/internal/integration/auth_test.go::TestSettingsAndProfile`, `backend/internal/integration/scheduled_test.go::TestCollectionReadEndpoints`, `frontend/application/composables/use-view-preferences-sync.spec.ts::lets the server win on a device without sync history` |
| RF-06 | CRUD de entidades unificadas | `backend/internal/domain/entity/entity_test.go::TestEntityValidateRejects`, `backend/internal/integration/collection_test.go::TestEntityLifecycle`, `backend/internal/integration/collection_test.go::TestEntityValidationAndMassAssignment`, `backend/internal/integration/scheduled_test.go::TestEntityDuplicate` |
| RF-07 | Jerarquía con override de ubicación y sin ciclos | `backend/internal/domain/entity/invariants_test.go::TestCheckPlacement`, `backend/internal/integration/collection_test.go::TestLocationOverrideAndCycles` |
| RF-08 | Etiquetas jerárquicas (profundidad 5, sin ciclos) | `backend/internal/domain/taxonomy/taxonomy_test.go::TestCheckPlacementDepth`, `backend/internal/domain/taxonomy/taxonomy_test.go::TestCheckPlacementCycle`, `backend/internal/integration/collection_test.go::TestTagHierarchyRules` |
| RF-09 | Adjuntos con BLAKE3 y miniaturas EXIF | `backend/internal/integration/phase5_test.go::TestAttachmentsUploadThumbnailAndSafeServing`, `backend/internal/adapters/outbound/imaging/thumbnail_test.go::FuzzJPEGOrientation` |
| RF-10 | Búsqueda avanzada con SQL o Meilisearch | `backend/internal/adapters/outbound/search/database_test.go::TestDatabaseSearch`, `backend/internal/adapters/outbound/search/meilisearch_test.go::TestMeilisearchIndexSearchAndIsolation` |
| RF-15 | Editor visual de plantillas de etiquetas | `frontend/domain/labels.spec.ts::has the 17 placeholders and fills only known ones`, `tests/e2e/specs/label-editor.spec.ts::label editor: add text and QR, save with Ctrl+S and get a server preview` |
| RF-16 | Impresión PDF/PNG, por lotes, rango y comando | `backend/internal/integration/phase6_test.go::TestLabelRenderingAndLimits`, `backend/internal/integration/phase6_test.go::TestLabelPrinting`, `backend/internal/adapters/outbound/labelmaker/labelmaker_test.go::TestSplitCommand` |
| RF-20 | Miembros, invitaciones y tipos de entidad | `backend/internal/integration/collection_test.go::TestGroupsMembersAndInvitations`, `backend/internal/integration/collection_test.go::TestEntityTypesAndTemplates`, `backend/internal/integration/scheduled_test.go::TestCollectionReadEndpoints` |
| RF-22 | CSV a prueba de *formula injection* | `backend/internal/adapters/outbound/reporting/csv_test.go::TestNeutralize`, `backend/internal/adapters/outbound/reporting/csv_test.go::FuzzCSVRead`, `backend/internal/integration/phase5_test.go::TestCSVImportExportRoundTrip` |
| RF-23 | Backup y restauración ZIP | `backend/internal/adapters/outbound/reporting/backup_test.go::TestBackupRoundTrip`, `backend/internal/adapters/outbound/reporting/backup_test.go::TestBackupRejectsMaliciousArchives`, `backend/internal/integration/phase5_test.go::TestBackupExportAndRestore` |
| RF-24 | Borrado total del inventario | `backend/internal/integration/phase5_test.go::TestWipeInventory`, `tests/e2e/specs/wipe-inventory.spec.ts::wipe inventory deletes every item after typed confirmation`, `tests/e2e/specs/wipe-inventory.spec.ts::a member who is not the owner cannot see the Danger Zone` |

## Requisitos no funcionales

| ID | Requisito | Tests |
|---|---|---|
| RNF-01 | Dominio puro; ningún handler accede a Ent ni SQL | `backend/internal/archtest/arch_test.go::TestDependencyRule`, `backend/internal/archtest/arch_test.go::TestCheckDetectsViolations`, `frontend/tests/architecture.spec.ts::respects the dependency rule in every import` |
| RNF-02 | BOLA: aislamiento entre colecciones | `backend/internal/integration/bola_test.go::TestBOLASweepOverEveryParameterizedRoute`, `backend/internal/integration/collection_test.go::TestCrossTenantAccessIsBlocked`, `backend/internal/adapters/outbound/persistence/ent/repo/isolation_test.go::TestCrossTenantReadsAndWritesAreBlocked`, `backend/internal/adapters/inbound/ws/hub_test.go::TestBroadcastOnlyToSameTenant` |
| RNF-03 | Argon2id, tiempo constante, sin enumeración | `backend/internal/adapters/outbound/security/crypto_test.go::TestArgon2idUsesNISTParameters`, `backend/internal/integration/auth_test.go::TestLoginDoesNotEnumerateAccounts` |
| RNF-04 | Límite de intentos con `429` y `Retry-After` | `backend/internal/integration/auth_test.go::TestBruteForceIsRateLimited`, `backend/internal/adapters/inbound/http/mid/mid_test.go::TestFailureLimiterBackoffIsCapped` |
| RNF-05 | SSRF (DNS64, metadatos cloud) en notifiers, IA y sidecar | `backend/internal/adapters/outbound/security/ssrf_test.go::TestPublicOnlyPolicyBlocksNonPublicAddresses`, `backend/internal/adapters/outbound/notify/notify_test.go::TestShoutrrrBlocksInternalTargets`, `backend/internal/integration/phase5_test.go::TestNotifiersAndSSRF`, `bravohome-ai/test/ssrf.test.js::isBlockedAddress bloquea direcciones no públicas` |
| RNF-06 | SVG, CSV, Zip Slip / Zip Bomb, comandos sin shell | `backend/internal/adapters/outbound/security/svg_test.go::FuzzSanitizeSVG`, `backend/internal/adapters/outbound/reporting/backup_test.go::TestCheckEntryName`, `backend/internal/integration/phase5_test.go::TestBackupImportRejectsMaliciousZipAndNonOwners`, `backend/internal/adapters/outbound/labelmaker/labelmaker_test.go::TestSplitCommand` |
| RNF-07 | OWASP LLM Top 10 | `backend/internal/adapters/outbound/ai/ai_test.go::TestLookupByTextBuildsDelimitedPromptAndNormalizes`, `backend/internal/integration/phase6_test.go::TestAILookupEndpoints` |
| RNF-08 | Pepper ≥ 32 bytes y secretos redactados | `backend/internal/infrastructure/config/config_test.go::TestLoadRejectsShortPepper`, `backend/internal/infrastructure/config/config_test.go::TestSecretsAreRedacted` |
| RNF-09 | Auditoría de seguridad sin secretos ni PII | `backend/internal/infrastructure/audit/audit_test.go::TestRecordWritesStructuredJSONWithoutSecrets`, `backend/internal/integration/scheduled_test.go::TestForgotPasswordFailuresAreAudited`, `backend/internal/integration/phase5_test.go::TestBackupExportAndRestore` |
| RNF-10 | Binario estático con SPA embebida | `backend/internal/adapters/inbound/http/static/static_test.go::TestCSPAllowsOnlyTheInlineScriptsByHash`, `backend/internal/adapters/inbound/http/static/static_test.go::TestCSPHashesInlineImportMap`, `.github/workflows/ci.yml::multiarch` |
| RNF-11 | Funcionalidad idéntica en SQLite y PostgreSQL | `backend/internal/adapters/outbound/persistence/ent/repo/schema_test.go::TestSchemaMatchesMigrations`, `backend/internal/adapters/outbound/persistence/ent/repo/schema_test.go::TestBhFoldIsEquivalent` |
| RNF-13 | Cobertura > 85 % en dominio y casos de uso | `backend/internal/integration/faults_test.go::TestDatabaseFaultsSurfaceAsGeneric500`, `backend/internal/integration/faults_test.go::TestAuthFaultsSurfaceAsGeneric500`, `backend/internal/integration/scheduled_test.go::TestDailyMaintenanceNotifications` |
| RNF-14 | 0 HIGH/CRITICAL, SBOM y firma | `.github/workflows/ci.yml::images`, `.github/workflows/ci.yml::frontend`, `.github/workflows/ci.yml::release` |
| RNF-15 | Contenedor sin root, solo lectura, sin capacidades | `backend/cmd/healthcheck/main_test.go::TestCheck`, `.github/workflows/ci.yml::images` |
