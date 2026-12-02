import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// En desarrollo (`npm run dev`), Vite sirve las pantallas en el puerto 5173 y manda /api al
// gateway, que tiene que estar levantado con `docker compose up`. Así no hace falta habilitar
// ese origen en el CORS del gateway, que solo deja entrar al frontend del compose (15.25).
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
});
