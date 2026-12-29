#!/usr/bin/env bash
# Crea un .env de demostración la primera vez que se abre el codespace.
# No sobrescribe un .env existente.
set -euo pipefail
cd "$(dirname "$0")/.."

if [ -f .env ]; then
  echo ".env ya existe: no se modifica."
  exit 0
fi

cp .env.example .env

# Pepper aleatorio (obligatorio, >= 32 bytes) y modo demo con datos de ejemplo.
pepper="$(openssl rand -base64 48 | tr -d '\n')"
pepper_var=BRAVOHOME_AUTH_API_KEY_PEPPER
sed -i "s|^${pepper_var}=.*|${pepper_var}=${pepper}|" .env
sed -i "s|^BRAVOHOME_DEMO=.*|BRAVOHOME_DEMO=true|" .env

# IA opcional: si existe un secreto de Codespaces llamado GEMINI_API_KEY,
# se usa para la IA integrada y para el sidecar.
if [ -n "${GEMINI_API_KEY:-}" ]; then
  sed -i "s|^BRAVOHOME_AI_GEMINI_API_KEY=.*|BRAVOHOME_AI_GEMINI_API_KEY=${GEMINI_API_KEY}|" .env
  sed -i "s|^GEMINI_API_KEY=.*|GEMINI_API_KEY=${GEMINI_API_KEY}|" .env
  echo "IA activada con el secreto GEMINI_API_KEY."
else
  echo "Sin GEMINI_API_KEY: todo funciona salvo los botones de IA."
fi

echo ".env de demostración creado."
