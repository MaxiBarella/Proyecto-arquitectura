# Gateway y balanceador del sistema (15.1, 15.3): un solo NGINX con dos archivos.
# Solo atiende la API: el frontend tiene su propio contenedor (15.25, frontend/Dockerfile).
# La imagen oficial ya trae el módulo njs, que corre el script del token (15.4).
FROM nginx:1.28-alpine

RUN rm /etc/nginx/conf.d/default.conf

# Valores del límite de tráfico (15.8). El Docker Compose los puede cambiar.
# GATEWAY_CLIMA_API_KEY es la clave del frontend para leer el clima del encabezado (15.24).
# GATEWAY_CORS_ORIGIN es el origen del frontend, el único al que el navegador le deja leer
# las respuestas de la API (15.25).
# El filtro hace que la plantilla reemplace solo las variables GATEWAY_*.
ENV GATEWAY_RATE_LIMIT=20 \
    GATEWAY_RATE_BURST=40 \
    GATEWAY_CLIMA_API_KEY= \
    GATEWAY_CORS_ORIGIN=http://localhost:3000 \
    NGINX_ENVSUBST_FILTER=^GATEWAY_

COPY nginx.conf /etc/nginx/nginx.conf
COPY balanceo.conf /etc/nginx/conf.d/balanceo.conf
# La imagen reemplaza las variables GATEWAY_* al arrancar y deja el resultado en conf.d/gateway.conf.
COPY gateway.conf.template /etc/nginx/templates/gateway.conf.template
COPY cors.conf /etc/nginx/cors.conf
COPY jwt.js /etc/nginx/njs/jwt.js
# Corre antes de arrancar NGINX y lo frena si la clave es muy corta (15.21).
COPY --chmod=755 verifica-jwt-secret.sh /docker-entrypoint.d/05-verifica-jwt-secret.sh
