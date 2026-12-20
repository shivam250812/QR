import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    // Send /api/* to the Go server. The browser sees one origin (localhost:5173),
    // so session cookies work without CORS or SameSite=None.
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
})
