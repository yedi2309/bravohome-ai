import { expect, test } from '@playwright/test'
import { freshCollection, loginAPI, users } from './helpers'

/**
 * Sidecar bravohome-ai (Fase 9, secuencia 3): la SPA servida a través del
 * proxy lleva inject.js; el botón "Obtener info con IA" rellena el modal con
 * la propuesta (Gemini falso del arnés) y nada se guarda hasta pulsar Crear.
 *
 * El backend debe confiar en X-Forwarded-Host del sidecar
 * (BRAVOHOME_OPTIONS_TRUST_PROXY=true), si no las mutaciones con cookie
 * fallarían la comprobación de origen.
 */
const SIDECAR = process.env.BRAVOHOME_E2E_SIDECAR_URL ?? 'http://localhost:7746'

test.use({ baseURL: SIDECAR })

test('el sidecar inyecta su script y expone /__ai/health', async ({ page, request }) => {
  const health = await request.get('/__ai/health')
  expect(await health.json()).toEqual({ ok: true, model: 'gemini-e2e', keySet: true })

  const html = await (await request.get('/')).text()
  expect(html).toContain('<script src="/__ai/inject.js" defer></script></head>')

  // La CSP de la SPA sigue vigente y admite el script (mismo origen).
  const errors: string[] = []
  page.on('console', m => m.type() === 'error' && errors.push(m.text()))
  await page.goto('/')
  await expect(page.getByTestId('auth-submit')).toBeVisible()
  await expect(page.locator('script[src="/__ai/inject.js"]')).toHaveCount(1)
  await expect(page.locator('link[data-bhai]')).toHaveCount(1)
  expect(errors.filter(e => /Content Security Policy|inject\.js/i.test(e))).toEqual([])
})

test('/__ai/fill exige sesión válida', async ({ request }) => {
  const res = await request.post('/__ai/fill', { data: { prompt: 'taladro' } })
  expect(res.status()).toBe(401)
})

test('Obtener info con IA rellena el modal y el artículo se crea a través del proxy', async ({ page }) => {
  const { owner } = users()
  await loginAPI(page, owner)
  const g = await freshCollection(page)
  await page.goto('/home')

  await page.getByRole('button', { name: 'Nuevo artículo' }).first().click()
  const dialog = page.getByRole('dialog')
  // La SPA tiene su propio botón de IA (integrada); el del sidecar es .bhai-button.
  const ai = dialog.locator('.bhai-button')
  await expect(ai).toBeVisible()

  await expect(ai).toHaveText(/Obtener info con IA/)
  await ai.click()
  await dialog.getByLabel('Obtener info con IA').fill('taladro bosch 12v azul')
  await dialog.getByRole('button', { name: 'Buscar', exact: true }).click()
  await expect(dialog.locator('.bhai-status')).toContainText('Formulario rellenado', { timeout: 20_000 })

  // Propuesta aplicada al formulario (setters nativos + eventos de Vue).
  await expect(dialog.getByTestId('create-name')).toHaveValue('Taladro Bosch GSR 12V-15')
  await expect(dialog.locator('#item-mfr')).toHaveValue('Bosch')
  await expect(dialog.locator('#item-model')).toHaveValue('0601868109')
  await expect(dialog.locator('#item-price')).toHaveValue('89.9')
  await expect(dialog.locator('#item-from')).toHaveValue('Amazon')
  await expect(dialog.locator('#item-desc')).toHaveValue(/Taladro atornillador compacto/)
  // Selecciona la etiqueta existente (sin distinguir mayúsculas) y solo
  // sugiere la nueva: crearla sería una escritura sin confirmación.
  await expect(dialog.locator('#item-tags')).toContainText('Electronics')
  await expect(dialog.locator('#item-tags')).not.toContainText('Bricolaje IA')
  await expect(dialog.locator('.bhai-status')).toContainText('Etiquetas sugeridas que no existen: Bricolaje IA')
  await expect(page.getByRole('listbox')).toHaveCount(0)
  await expect(dialog.locator('ul img')).toHaveCount(1)
  await expect(dialog.locator('.bhai-sources a')).toHaveAttribute('rel', 'noopener noreferrer')

  // Nada se ha guardado todavía: la IA solo propone (OWASP LLM01).
  const before = await (await page.request.get('/api/v1/entities?q=Taladro', { headers: { 'X-Tenant': g.id } })).json() as { total: number }
  expect(before.total).toBe(0)

  await dialog.getByTestId('create-submit').click()
  await expect(page.getByRole('dialog')).toHaveCount(0)

  // Creado a través del proxy, con los datos de compra y la foto.
  await expect.poll(async () => {
    const list = await (await page.request.get('/api/v1/entities?q=Taladro', { headers: { 'X-Tenant': g.id } })).json() as { items: { id: string, imageId?: string }[] }
    return list.items.length
  }).toBe(1)
  const list = await (await page.request.get('/api/v1/entities?q=Taladro', { headers: { 'X-Tenant': g.id } })).json() as { items: { id: string }[] }
  const item = await (await page.request.get(`/api/v1/entities/${list.items[0]!.id}`, { headers: { 'X-Tenant': g.id } })).json() as Record<string, unknown>
  expect(item).toMatchObject({ name: 'Taladro Bosch GSR 12V-15', manufacturer: 'Bosch', modelNumber: '0601868109', purchasePrice: 89.9, purchaseFrom: 'Amazon' })
  expect((item.tagIds as string[]).length).toBe(1)
  const tags = await (await page.request.get('/api/v1/tags', { headers: { 'X-Tenant': g.id } })).json() as { name: string }[]
  expect(tags.map(t => t.name)).not.toContain('Bricolaje IA')
  await expect.poll(async () => {
    const full = await (await page.request.get(`/api/v1/entities/${list.items[0]!.id}`, { headers: { 'X-Tenant': g.id } })).json() as { attachments?: unknown[] }
    return full.attachments?.length ?? 0
  }).toBe(1)
})
