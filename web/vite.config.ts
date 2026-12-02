import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// @webspatial/react-sdk@2.0.0 uses runtime detection + tsconfig jsxImportSource.
export default defineConfig({
  plugins: [react()],
  server: {
    host: '127.0.0.1',
    port: 5173,
  },
  preview: {
    host: '127.0.0.1',
    port: 4173,
  },
  optimizeDeps: {
    include: ['react', 'react-dom'],
  },
})
