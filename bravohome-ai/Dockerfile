# bravohome-ai — sidecar opcional (Node 22 Alpine, sin dependencias npm).
# Imagen base fijada por digest (T1195.002); Dependabot propone las actualizaciones.
FROM node:22-alpine@sha256:83d923b3c7447fd998cbada9d918d67f64efc7375a104f4ce681f0e8cd496400

ENV NODE_ENV=production \
    PORT=8080

# El sidecar no tiene dependencias: se eliminan npm, corepack y yarn de la
# imagen base. No se usan en ejecución y concentraban todas las
# vulnerabilidades HIGH/CRITICAL que detectaba Trivy (ADR-019). apk upgrade
# aplica los parches de seguridad de Alpine (p. ej. busybox) sin esperar a un
# digest nuevo de la imagen base.
RUN apk upgrade --no-cache && \
    rm -rf /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/corepack /opt/yarn-* \
      /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack /usr/local/bin/yarn /usr/local/bin/yarnpkg

WORKDIR /app
COPY --chown=root:root --chmod=0444 server.js inject.js inject.css ./

# Usuario no root de la imagen oficial.
USER node
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["node", "-e", "fetch('http://127.0.0.1:'+(process.env.PORT||8080)+'/__ai/health').then(r=>process.exit(r.ok?0:1),()=>process.exit(1))"]

CMD ["node", "server.js"]
