# El frontend, separado del gateway (15.25): un contenedor propio que solo sirve los archivos
# de la interfaz. El navegador le pide la API al gateway, en otro origen, con CORS.

# 1. Compila el frontend: deja los archivos estáticos en /frontend/dist.
FROM node:24-alpine AS compilacion
WORKDIR /frontend
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
# Dónde está el gateway, visto desde el navegador. Vite lo deja escrito en el JavaScript al
# compilar: si el gateway cambia de dirección, hay que volver a construir la imagen.
ARG VITE_API_URL=http://localhost:8080
ENV VITE_API_URL=$VITE_API_URL
RUN npm run build

# 2. Un NGINX que solo sirve archivos: no tiene rutas de la API ni verifica tokens.
FROM nginx:1.28-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=compilacion /frontend/dist /usr/share/nginx/html
