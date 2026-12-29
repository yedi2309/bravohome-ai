#!/usr/bin/env bash
# Levanta la pila cada vez que arranca el codespace.
# La primera vez compila las imágenes (unos 5-10 minutos).
set -euo pipefail
cd "$(dirname "$0")/.."

# docker-in-docker puede tardar unos segundos en estar listo.
for _ in $(seq 1 30); do
  docker info >/dev/null 2>&1 && break
  sleep 2
done

docker compose up -d --build

cat <<'EOF'

============================================================
 BravoHome está arrancando.
 Abre la pestaña "Ports" y entra en el puerto 7746.
   Usuario:    demo@example.com
   Contraseña: demodemo
 Estado: docker compose ps   ·   Logs: docker compose logs -f
============================================================
EOF
