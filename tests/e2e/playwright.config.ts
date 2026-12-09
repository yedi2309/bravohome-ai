import { randomBytes } from 'node:crypto'
import { defineConfig, devices } from '@playwright/test'

/**
 * E2E de BravoHome contra el binario con la SPA embebida (Fase 8).
 *
 *  - BRAVOHOME_E2E_URL: instancia ya arrancada (por defecto http://localhost:7745).
 *  - BRAVOHOME_E2E_BINARY: si se indica, Playwright arranca ese binario en
 *    modo demo con una base SQLite temporal (CI).
 *  - PW_CHANNEL: navegador del sistema (p. ej. msedge) en vez del Chromium
 *    descargado por Playwright.
 *
 *  - BRAVOHOME_E2E_SIDECAR_URL: sidecar bravohome-ai (por defecto
 *    http://localhost:7746). Playwright arranca `sidecar-harness.cjs` (el
 *    sidecar real con un Gemini falso) delante de la instancia; con
 *    BRAVOHOME_E2E_SIDECAR=0 no se arranca y `sidecar.spec.ts` se omite.
 *
 * La instancia debe tener el registro abierto: `global-setup.ts` registra dos
 * usuarios y cada test crea su propia colección, así los tests son
 * independientes y no tocan la cuenta demo.
 */
const baseURL = process.env.BRAVOHOME_E2E_URL ?? 'http://localhost:7745'
const channel = process.env.PW_CHANNEL
// Pepper aleatorio por ejecución si no se proporciona (nunca un literal en el repo).
const pepper = process.env.BRAVOHOME_AUTH_API_KEY_PEPPER ?? randomBytes(48).toString('base64')
const sidecar = process.env.BRAVOHOME_E2E_SIDECAR !== '0'
const sidecarURL = process.env.BRAVOHOME_E2E_SIDECAR_URL ?? 'http://localhost:7746'

export default defineConfig({
  testDir: './specs',
  globalSetup: './global-setup.ts',
  outputDir: './test-results',
  timeout: 60_000,
  expect: { timeout: 10_000 },
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['github'], ['html', { open: 'never' }]] : [['list']],
  use: {
    baseURL,
    locale: 'es-ES',
    timezoneId: 'Europe/Madrid',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    ...(channel ? { channel } : {}),
  },
  projects: [
    {
      name: 'desktop',
      use: { ...devices['Desktop Chrome'], ...(channel ? { channel } : {}) },
      ...(sidecar ? {} : { testIgnore: /sidecar\.spec\.ts/ }),
    },
    { name: 'mobile', use: { ...devices['Pixel 7'], ...(channel ? { channel } : {}) }, testMatch: /(visual|liquid-glass)\.spec\.ts/ },
  ],
  webServer: [
    ...(process.env.BRAVOHOME_E2E_BINARY
      ? [{
          command: process.env.BRAVOHOME_E2E_BINARY,
          // La instancia debe tener el registro abierto y no estar en modo demo.
          url: `${baseURL}/api/v1/status`,
          reuseExistingServer: false,
          timeout: 60_000,
          env: {
            // Sin modo demo: el backend prohíbe Wipe Inventory en demo.
            BRAVOHOME_DEMO: 'false',
            BRAVOHOME_WEB_PORT: new URL(baseURL).port || '7745',
            BRAVOHOME_DATABASE_SQLITE_PATH: './.data/e2e.db?_pragma=busy_timeout=999&_pragma=journal_mode=WAL&_fk=1&_time_format=sqlite',
            BRAVOHOME_STORAGE_PREFIX_PATH: '.data/e2e',
            BRAVOHOME_AUTH_API_KEY_PEPPER: pepper,
            BRAVOHOME_AUTH_RATE_LIMIT_ENABLED: 'false',
            BRAVOHOME_OPTIONS_ALLOW_REGISTRATION: 'true',
            BRAVOHOME_OPTIONS_GITHUB_RELEASE_CHECK: 'false',
            // El sidecar envía X-Forwarded-Host (comprobación de origen).
            BRAVOHOME_OPTIONS_TRUST_PROXY: 'true',
          },
        }]
      : []),
    ...(sidecar
      ? [{
          command: 'node sidecar-harness.cjs',
          url: `${sidecarURL}/__ai/health`,
          reuseExistingServer: !process.env.CI,
          timeout: 30_000,
          env: { BRAVOHOME_E2E_URL: baseURL, BRAVOHOME_E2E_SIDECAR_PORT: new URL(sidecarURL).port || '7746' },
        }]
      : []),
  ],
})
