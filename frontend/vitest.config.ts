import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitest/config'

// Vitest sin Nuxt: domain/, shared/ y application/ no dependen del framework,
// y adapters/ se prueba con dobles (fetch, WebSocket, Storage).
export default defineConfig({
  resolve: {
    alias: { '~': fileURLToPath(new URL('./', import.meta.url)) },
  },
  test: {
    environment: 'node',
    include: ['**/*.spec.ts'],
    exclude: ['node_modules/**', '.nuxt/**', '.output/**'],
    coverage: {
      provider: 'v8',
      include: ['domain/**', 'shared/**', 'application/**', 'adapters/**'],
      exclude: ['**/*.spec.ts', 'adapters/api/types/**', 'adapters/plugins/**'],
    },
  },
})
