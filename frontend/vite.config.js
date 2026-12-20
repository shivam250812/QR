import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  // Read settings from the project's one .env (next to docker-compose.yml).
  // Only VITE_* variables ever reach the browser bundle, so the database
  // password and Admin credentials in that file stay server-side.
  envDir: '..',
  server: {
    // Send /api/* to the Go server. The browser sees one origin (localhost:5173),
    // so session cookies work without CORS or SameSite=None.
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
})
