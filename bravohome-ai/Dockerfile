# bravohome-ai — sidecar opcional (Node 22 Alpine, sin dependencias npm).
# Imagen base fijada por digest (T1195.002); Dependabot propone las actualizaciones.
FROM node:25-alpine@sha256:bdf2cca6fe3dabd014ea60163eca3f0f7015fbd5c7ee1b0e9ccb4ced6eb02ef4

ENV NODE_ENV=production \
    PORT=8080

# El sidecar no tiene dependencias: se eliminan npm, corepack y yarn de la
# imagen base. No se usan en ejecución y concentraban todas las
# vulnerabilidades HIGH/CRITICAL que detectaba Trivy (ADR-019).
RUN rm -rf /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/corepack /opt/yarn-* \
      /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack /usr/local/bin/yarn /usr/local/bin/yarnpkg

WORKDIR /app
COPY --chown=root:root --chmod=0444 server.js inject.js inject.css ./

# Usuario no root de la imagen oficial.
USER node
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["node", "-e", "fetch('http://127.0.0.1:'+(process.env.PORT||8080)+'/__ai/health').then(r=>process.exit(r.ok?0:1),()=>process.exit(1))"]

CMD ["node", "server.js"]
