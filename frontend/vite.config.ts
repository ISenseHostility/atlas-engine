import { defineConfig } from 'vite';

// The Go server embeds the build output, so it lands inside the backend tree.
// In development the API (and its WebSocket) is proxied to the Go server.
export default defineConfig({
  build: {
    outDir: '../backend/internal/web/dist',
    emptyOutDir: true,
    target: 'es2022',
  },
  server: {
    proxy: {
      '/api': { target: 'http://localhost:8080', ws: true },
    },
  },
});
