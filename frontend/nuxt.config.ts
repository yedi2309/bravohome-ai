import Icons from 'unplugin-icons/vite'

// Configuración de la SPA (sección 5.1 de la especificación).
//
// Capas (Clean Architecture, AGENT.md regla 1): ui -> adapters -> application
// -> domain. Nuxt solo escanea ui/ (páginas, layouts, middleware) y
// adapters/plugins (composition root); no hay auto-imports de código propio
// ni de componentes, para que la regla de dependencias sea verificable con
// imports explícitos (tests/architecture.spec.ts y eslint.config.mjs).
export default defineNuxtConfig({
  compatibilityDate: '2026-12-01',
  ssr: false,
  srcDir: '.',
  dir: {
    pages: 'ui/pages',
    layouts: 'ui/layouts',
    middleware: 'ui/middleware',
    plugins: 'adapters/plugins',
    public: 'public',
  },
  // components.dirs vacío: todos los .vue se importan explícitamente.
  components: { dirs: [] },
  // Sin auto-imports: Vue, Pinia y Nuxt también se importan de forma
  // explícita (ADR-016).
  imports: { autoImport: false },

  modules: ['@pinia/nuxt', '@nuxtjs/tailwindcss', '@vite-pwa/nuxt', '@nuxt/eslint'],

  css: ['~/ui/assets/css/themes.css', '~/ui/assets/css/main.css'],

  tailwindcss: {
    cssPath: false,
    configPath: 'tailwind.config.ts',
    viewer: false,
  },

  app: {
    head: {
      htmlAttrs: { lang: 'es', 'data-theme': 'glassdark', class: 'dark' },
      title: 'BravoHome',
      meta: [
        { name: 'viewport', content: 'width=device-width, initial-scale=1, viewport-fit=cover' },
        { name: 'theme-color', content: '#1B365D' },
        { name: 'color-scheme', content: 'light dark' },
        { name: 'description', content: 'Inventario doméstico y profesional multi-colección' },
      ],
      link: [{ rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' }],
      // Script bloqueante: aplica el tema guardado antes del montaje (sin FOUC).
      script: [{ src: '/set-theme.js', tagPosition: 'head' }],
    },
  },

  // Proxy de desarrollo hacia el backend Go. changeOrigin: false conserva el
  // Host original para que las cookies funcionen también desde la LAN.
  nitro: {
    devProxy: {
      '/api': { target: 'http://localhost:7745/api', ws: true, changeOrigin: false },
    },
  },

  pwa: {
    registerType: 'autoUpdate',
    manifest: {
      name: 'BravoHome',
      short_name: 'BravoHome',
      lang: 'es',
      description: 'Inventario doméstico y profesional multi-colección',
      start_url: '/home',
      scope: '/',
      display: 'standalone',
      theme_color: '#1B365D',
      background_color: '#EEF2F8',
      icons: [
        { src: '/pwa-icon.svg', sizes: 'any', type: 'image/svg+xml', purpose: 'any' },
        { src: '/pwa-maskable.svg', sizes: 'any', type: 'image/svg+xml', purpose: 'maskable' },
      ],
    },
    workbox: {
      navigateFallback: '/',
      navigateFallbackDenylist: [/^\/api/, /^\/swagger/],
      globPatterns: ['**/*.{js,css,html,svg,png,ico,woff2}'],
      runtimeCaching: [
        {
          // GET /api con NetworkFirst y 24 h de TTL. Se excluyen sesión,
          // perfil y WebSocket: no deben servirse desde caché.
          urlPattern: ({ url, request }) =>
            request.method === 'GET'
            && url.pathname.startsWith('/api/')
            && !url.pathname.startsWith('/api/v1/users/')
            && !url.pathname.startsWith('/api/v1/ws/'),
          handler: 'NetworkFirst',
          options: {
            cacheName: 'bravohome-api',
            networkTimeoutSeconds: 5,
            expiration: { maxAgeSeconds: 60 * 60 * 24, maxEntries: 500 },
            cacheableResponse: { statuses: [200] },
          },
        },
      ],
    },
    client: { installPrompt: true },
    devOptions: { enabled: false },
  },

  vite: {
    // Iconos MDI compilados a componentes (~icons/mdi/*): solo los usados
    // entran en el bundle y no se pide nada a la red.
    plugins: [Icons({ compiler: 'vue3', scale: 1 })],
    worker: { format: 'es' },
    optimizeDeps: { include: ['fabric', '@zxing/library', '@tanstack/vue-table', 'fuzzysort'] },
  },

  eslint: {
    config: { stylistic: false },
  },

  typescript: {
    strict: true,
    typeCheck: false,
    // Con srcDir '.', el tsconfig de la app incluye "../**/*" y Nuxt solo
    // excluye "../../node_modules": sin esto vue-tsc compila node_modules.
    tsConfig: {
      exclude: ['../node_modules', '../.output', '../public'],
      compilerOptions: { noUncheckedIndexedAccess: true },
    },
  },

  devtools: { enabled: false },
  telemetry: false,
})
