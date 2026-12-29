#!/usr/bin/env bash
# Se ejecuta al abrir el codespace (postAttachCommand), en una terminal
# visible: espera a que BravoHome responda y muestra cómo entrar.
set -uo pipefail
cd "$(dirname "$0")/.."

url="http://localhost:7746"
if [ -n "${CODESPACE_NAME:-}" ] && [ -n "${GITHUB_CODESPACES_PORT_FORWARDING_DOMAIN:-}" ]; then
  url="https://${CODESPACE_NAME}-7746.${GITHUB_CODESPACES_PORT_FORWARDING_DOMAIN}"
fi

echo "==> Esperando a que BravoHome responda en el puerto 7746..."
ok=false
for _ in $(seq 1 180); do
  if curl -fsS -o /dev/null http://localhost:7746/__ai/health 2>/dev/null; then
    ok=true
    break
  fi
  sleep 5
done

if [ "$ok" != true ]; then
  cat <<EOF

BravoHome todavía no responde. Puede que siga compilando o que haya fallado.
  Estado:  docker compose ps
  Logs:    docker compose logs --tail 50
  Volver a levantarlo:  bash .devcontainer/start.sh
EOF
  exit 0
fi

cat <<EOF

============================================================
 BravoHome está listo
   URL:        ${url}
               (o pestaña "Ports" -> puerto 7746 -> icono del globo)
   Usuario:    demo@example.com
   Contraseña: demodemo

 IA externa: Perfil -> Inteligencia artificial
   (Gemini, Anthropic, OpenAI y Google Cloud Vision)

 Estado: docker compose ps   ·   Logs: docker compose logs -f
============================================================
EOF
