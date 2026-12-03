import { defineConfig } from 'vite';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = dirname(fileURLToPath(import.meta.url));

export default defineConfig({
  build: {
    emptyOutDir: false,
    outDir: resolve(root, '../static'),
    lib: {
      entry: resolve(root, 'src/release-plan-import.mjs'),
      formats: ['es'],
      fileName: () => 'release_plan_import.js',
    },
    rolldownOptions: {
      output: { chunkFileNames: 'plan-import/[name].js' },
    },
  },
});
