# Política de Seguridad de BravoHome

## Versiones soportadas

| Versión | Soporte de seguridad |
|---|---|
| Rama `main` | ✅ |
| Última versión publicada | ✅ |
| Versiones anteriores | ❌ |

## Cómo reportar una vulnerabilidad

No abras un issue público para vulnerabilidades.

1. Usa **GitHub Security Advisories** del repositorio ("Report a vulnerability") o escribe a [EMAIL_SEGURIDAD].
2. Incluye la versión afectada, los pasos para reproducir, el impacto estimado y, si la tienes, una propuesta de mitigación.
3. No accedas a datos de terceros ni degrades el servicio durante la investigación.

## Compromisos de respuesta (divulgación coordinada)

| Hito | Plazo objetivo |
|---|---|
| Acuse de recibo | 3 días hábiles |
| Evaluación inicial y severidad (CVSS 4.0) | 10 días hábiles |
| Parche para severidad crítica o alta | 30 días |
| Publicación del advisory | Al publicar el parche, con crédito al reportante si lo desea |

## Prácticas de seguridad del proyecto

El proyecto sigue Microsoft SDL, OWASP SAMM v2 y NIST SSDF (SP 800-218):

- **Requisitos y diseño.** Modelo de amenazas STRIDE y MITRE ATT&CK en [docs/threat-model.md](docs/threat-model.md), actualizado antes de cada nuevo endpoint o integración.
- **Implementación.** Requisitos OWASP ASVS L2, API Security Top 10 y LLM Top 10, recogidos en [AGENT.md](AGENT.md).
- **Verificación.** Escaneo de secretos (gitleaks), SAST (golangci-lint con gosec y Semgrep), SCA (govulncheck y `pnpm audit`), fuzzing, tests negativos de autorización y DAST con OWASP ZAP.
- **Cadena de suministro.** SBOM con Syft, escaneo de imagen con Trivy, imágenes base fijadas por digest y firma con Cosign.
- **Despliegue.** Contenedor distroless sin root (`65532`), sistema de ficheros de solo lectura, `cap_drop: ALL` y `no-new-privileges`.

## Respuesta a incidentes

- **Credenciales comprometidas.** Revocar todas las sesiones (`POST /api/v1/users/logout/all`) y borrar las API keys afectadas.
- **Rotación del pepper.** Cambiar `BRAVOHOME_AUTH_API_KEY_PEPPER` invalida todas las API keys existentes. Avisar a los usuarios para que las regeneren.
- **Restauración.** Recuperar desde un backup ZIP verificado (`manifest.json`) o desde una copia de la base de datos SQLite (WAL) o PostgreSQL.
- **CVE en dependencias.** Actualizar, regenerar el SBOM, volver a pasar Trivy y publicar una versión de parche.
