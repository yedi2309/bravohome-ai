# Despliegue en Synology (DSM 7.2, x86_64) con Portainer

Esta guía publica BravoHome en Internet con HTTPS. El proxy inverso de DSM termina TLS y reenvía el tráfico al sidecar `bravohome-ai`, que solo escucha en `127.0.0.1` del NAS. Detrás está BravoHome, que no se publica en el host.

```
Internet --HTTPS 443--> proxy inverso DSM --HTTP--> 127.0.0.1:7746 bravohome-ai --> bravohome:7745
```

| Fichero | Uso |
|---|---|
| `portainer-stack.yml` | Stack para pegar en Portainer |
| `stack.env.example` | Variables del stack (copiar, rellenar, no versionar) |

## 1. Construir y exportar las imágenes (en el PC)

```bash
TAG=$(git describe --tags --always)-1
docker build --platform linux/amd64 -f docker/Dockerfile.hardened --build-arg VERSION=$TAG -t bravohome:$TAG .
docker build --platform linux/amd64 -t bravohome-ai:$TAG ./bravohome-ai
docker save -o bravohome-images-$TAG.tar bravohome:$TAG bravohome-ai:$TAG
```

## 2. Importar las imágenes en Portainer

**Images > Import**, sube el `.tar` y confirma que aparecen `bravohome:<tag>` y `bravohome-ai:<tag>`. El stack usa `pull_policy: never`, así que nunca las busca en un registro.

## 3. Crear el stack

1. **Stacks > Add stack**, nombre `bravohome`, **Web editor**: pega `portainer-stack.yml`.
2. **Environment variables > Load variables from .env file** con tu copia de `stack.env.example`. Como mínimo hacen falta `BRAVOHOME_AUTH_API_KEY_PEPPER` y `BRAVOHOME_OPTIONS_HOSTNAME`.
3. **Deploy the stack**. Los dos contenedores deben quedar `healthy`; BravoHome tarda unos 20 s.

Los datos (SQLite, adjuntos y exports) se guardan en el volumen `bravohome_bravohome-data`.

## 4. Dominio, certificado y proxy inverso (DSM)

1. **Dominio:** Panel de control > Acceso externo > DDNS (p. ej. `tunombre.synology.me`) o un dominio propio apuntando a tu IP.
2. **Router:** redirige los puertos TCP 443 y 80 al NAS. El 80 solo lo necesita Let's Encrypt para validar el dominio.
3. **Certificado:** Panel de control > Seguridad > Certificado > Añadir > Let's Encrypt para el dominio.
4. **Proxy inverso:** Panel de control > Portal de inicio de sesión > Avanzado > Proxy inverso > Crear.
   - Origen: `HTTPS`, nombre de host = tu dominio, puerto `443`. Activa HSTS.
   - Destino: `HTTP`, `localhost`, puerto `7746`.
   - Pestaña **Encabezado personalizado** > Crear > **WebSocket**. Sin esto no llegan las actualizaciones en vivo.
5. **Certificado > Configuración:** asigna el certificado de Let's Encrypt a la entrada del proxy inverso.

El sidecar arranca con `TRUST_PROXY=true`: lee la IP real y el esquema HTTPS de las cabeceras `X-Forwarded-For` y `X-Forwarded-Proto` que añade DSM. Esas cabeceras dan las cookies `Secure` y hacen que el límite de intentos de login cuente cada IP por separado. Por eso el puerto del sidecar no debe publicarse nunca fuera de `127.0.0.1`.

## 5. Primera cuenta

1. Con `BRAVOHOME_OPTIONS_ALLOW_REGISTRATION=true`, abre `https://tu-dominio` y regístrate. La contraseña debe tener al menos 12 caracteres.
2. En Portainer cambia la variable a `false` y pulsa **Update the stack**.

## Actualizar

Compila con una etiqueta nueva, impórtala, cambia `IMAGE_TAG` en el stack y pulsa **Update the stack**. Para volver atrás basta con restaurar la etiqueta anterior.

## Copias de seguridad

El volumen está en `/volume1/@docker/volumes/bravohome_bravohome-data/_data`, una ruta que Hyper Backup no ve. Haz las copias de una de estas dos formas:
- con la exportación (backup) de colecciones de la propia aplicación;
- o cambiando el volumen por un bind mount en una carpeta compartida, por ejemplo `/volume1/docker/bravohome:/data`. La carpeta debe existir y pertenecer a `65532:65532`: `sudo chown -R 65532:65532 /volume1/docker/bravohome`.

## Problemas frecuentes

| Síntoma | Causa |
|---|---|
| `NanoCPUs can not be set` | Se añadió `cpus:`, que el kernel de Synology no admite: quítalo |
| 403 al guardar cambios | El dominio del navegador no coincide con el `Host` reenviado: revisa el nombre de host del proxy inverso |
| La lista no se refresca sola | Falta el encabezado WebSocket en el proxy inverso |
| `pull access denied` | La imagen con esa etiqueta no está importada: revisa `IMAGE_TAG` |
