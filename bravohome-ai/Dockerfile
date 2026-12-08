# bravohome-ai — sidecar opcional (Node 22 Alpine, sin dependencias npm).
# Imagen base fijada por digest (T1195.002); Dependabot propone las actualizaciones.
FROM node:22-alpine@sha256:4e5e4d771c83a7427bf92fa7706b43a3bb0e0374ff2583319a4af2e46e05e694

ENV NODE_ENV=production \
    PORT=8080

WORKDIR /app
COPY --chown=root:root --chmod=0444 server.js inject.js inject.css ./

# Usuario no root de la imagen oficial.
USER node
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["node", "-e", "fetch('http://127.0.0.1:'+(process.env.PORT||8080)+'/__ai/health').then(r=>process.exit(r.ok?0:1),()=>process.exit(1))"]

CMD ["node", "server.js"]
