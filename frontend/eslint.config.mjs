// @ts-check
import withNuxt from './.nuxt/eslint.config.mjs'

/**
 * Regla de dependencias de Clean Architecture (AGENT.md, regla 1):
 * ui -> adapters -> application -> domain; shared/ no depende de nadie.
 * tests/architecture.spec.ts hace la misma comprobación en Vitest.
 *
 * @param {string} name capa
 * @param {string[]} forbidden capas que no puede importar
 * @param {{ group: string[], message: string }[]} [extra] patrones adicionales
 * @returns {import('eslint').Linter.Config}
 */
function layer(name, forbidden, extra = []) {
  return {
    name: `bravohome/layer-${name}`,
    files: [`${name}/**/*.{ts,vue}`],
    rules: {
      'no-restricted-imports': ['error', {
        patterns: [
          ...forbidden.map(l => ({
            group: [`~/${l}/**`, `~~/${l}/**`, `@/${l}/**`, `**/${l}/**`, `../${l}/*`, `../../${l}/*`],
            message: `${name}/ no puede depender de ${l}/ (regla de dependencias).`,
          })),
          ...extra,
        ],
      }],
    },
  }
}

const frameworks = [{
  group: ['vue', 'vue-router', 'pinia', '#app', '#imports', '#components', 'nuxt', 'nuxt/*', '@vueuse/*'],
  message: 'domain/ y shared/ son TypeScript puro: sin Vue, Nuxt ni Pinia.',
}]

export default withNuxt(
  {
    ignores: ['adapters/api/types/data-contracts.ts', '.output/**', '.nuxt/**', 'public/set-theme.js'],
  },
  layer('domain', ['application', 'adapters', 'ui'], frameworks),
  layer('shared', ['domain', 'application', 'adapters', 'ui'], frameworks),
  layer('application', ['adapters', 'ui']),
  layer('adapters', ['ui']),
  {
    name: 'bravohome/ui-no-fetch',
    files: ['ui/**/*.{ts,vue}'],
    rules: {
      // La UI nunca llama a fetch ni maneja tokens (sección 5.1).
      'no-restricted-globals': ['error',
        { name: 'fetch', message: 'Usa useUserApi() (adapters/).' },
        { name: 'XMLHttpRequest', message: 'Usa useUserApi() (adapters/).' },
        { name: 'WebSocket', message: 'Usa useServerEvents() (adapters/).' },
        { name: 'localStorage', message: 'Usa usePreferences() (application/).' },
      ],
    },
  },
  {
    name: 'bravohome/security',
    rules: {
      // Prohibido v-html sin DOMPurify (AGENT.md): se exige revisión explícita.
      'vue/no-v-html': 'error',
      'no-eval': 'error',
      'no-implied-eval': 'error',
      'no-new-func': 'error',
    },
  },
  {
    name: 'bravohome/style',
    rules: {
      'vue/multi-word-component-names': 'off',
    },
  },
)
