#!/usr/bin/env bash
# Se ejecuta en cada arranque del codespace (postStartCommand): levanta la
# pila. Si faltan las imágenes (p. ej. falló la compilación inicial),
# docker compose las compila antes de arrancar.
set -euo pipefail
cd "$(dirname "$0")/.."

for _ in $(seq 1 60); do
  docker info >/dev/null 2>&1 && break
  sleep 2
done

docker compose up -d
