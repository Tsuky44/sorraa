import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [react()],
  server: {
    // In development the interface is served by Vite and the API by sorraa.
    proxy: { '/api': 'http://127.0.0.1:8787' },
  },
  test: { environment: 'node' },
})
