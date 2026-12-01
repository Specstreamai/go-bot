import { defineConfig } from 'vite'

export default defineConfig({
  root: 'renderer',
  // Shared Space and companion components use the renderer's React instance.
  resolve: { dedupe: ['react', 'react-dom'] },
  build: {
    outDir: '../dist',
    emptyOutDir: true,
    license: { fileName: 'assets/licenses.txt' },
    rolldownOptions: { output: { postBanner: '/* Bundled dependency licenses at /assets/licenses.txt */' } },
  },
})
