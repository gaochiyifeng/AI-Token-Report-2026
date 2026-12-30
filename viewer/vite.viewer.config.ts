import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath, URL } from 'node:url'

// Only the two embedded playback files are served by the client.
export default defineConfig({
  publicDir: false,
  define: { 'process.env.NODE_ENV': JSON.stringify('production') },
  plugins: [vue({ template: { transformAssetUrls: false } })],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  build: {
    target: 'es2022', rollupOptions: { output: { inlineDynamicImports: true } },
    outDir: 'viewer-dist', emptyOutDir: true, sourcemap: false,
    lib: { entry: 'src/annual-viewer.ts', formats: ['iife'], name: 'StarletterViewer', fileName: () => 'player.js' }
  }
})
