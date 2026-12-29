#!/usr/bin/env bash
# Se ejecuta una vez, al crear el codespace (postCreateCommand):
#   1. crea un .env de demostración (no toca uno existente);
#   2. compila las imágenes Docker, para que el primer arranque sea rápido.
# La salida se ve en el log de creación del codespace.
set -euo pipefail
cd "$(dirname "$0")/.."

if [ -f .env ]; then
  echo "==> .env ya existe: no se modifica."
else
  echo "==> Creando .env de demostración"
  cp .env.example .env
  # Pepper aleatorio (obligatorio, >= 32 bytes). También cifra las claves
  # de IA que guarde cada usuario: no lo cambies o habrá que reintroducirlas.
  pepper="$(openssl rand -base64 48 | tr -d '\n')"
  pepper_var=BRAVOHOME_AUTH_API_KEY_PEPPER
  sed -i "s|^${pepper_var}=.*|${pepper_var}=${pepper}|" .env
  # Modo demo: cuenta demo@example.com / demodemo con datos de ejemplo.
  sed -i "s|^BRAVOHOME_DEMO=.*|BRAVOHOME_DEMO=true|" .env
  # IA del servidor opcional: secreto de Codespaces GEMINI_API_KEY.
  if [ -n "${GEMINI_API_KEY:-}" ]; then
    sed -i "s|^BRAVOHOME_AI_GEMINI_API_KEY=.*|BRAVOHOME_AI_GEMINI_API_KEY=${GEMINI_API_KEY}|" .env
    sed -i "s|^GEMINI_API_KEY=.*|GEMINI_API_KEY=${GEMINI_API_KEY}|" .env
    echo "    IA del servidor activada con el secreto GEMINI_API_KEY."
  else
    echo "    Sin IA del servidor: cada usuario puede poner su clave en Perfil -> Inteligencia artificial."
  fi
fi

# docker-in-docker arranca con el contenedor; puede tardar unos segundos.
for _ in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  sleep 2
done

echo "==> Compilando las imágenes (la primera vez tarda 5-10 minutos)"
docker compose build
echo "==> Imágenes listas"
