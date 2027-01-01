import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// The Go server embeds server/dist, so that is where the build goes.
export default defineConfig({
  plugins: [vue()],
  build: { outDir: '../server/dist', emptyOutDir: true, chunkSizeWarningLimit: 900 },
  server: { port: 5173, proxy: { '/api': process.env.OPS_API || 'http://127.0.0.1:8090' } },
})
