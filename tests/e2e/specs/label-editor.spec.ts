import { expect, test } from '@playwright/test'
import { createItem, freshCollection, loginAPI, users } from './helpers'

/** HU etiquetas (RF-21): diseñar una etiqueta con texto y QR, guardar y previsualizar. */
test('label editor: add text and QR, save with Ctrl+S and get a server preview', async ({ page }) => {
  await loginAPI(page, users().owner)
  const { id: gid } = await freshCollection(page)
  await createItem(page, gid, 'Taladro percutor')

  // Crear el diseño desde la galería.
  await page.goto('/label-templates')
  await page.getByRole('button', { name: 'Nuevo diseño' }).first().click()
  await page.getByLabel('Nombre').fill('Etiqueta E2E')
  await page.getByRole('button', { name: 'Crear', exact: true }).click()
  await expect(page).toHaveURL(/\/label-templates\/[0-9a-f-]+\/edit$/)

  // Añadir texto y código QR.
  await page.getByRole('button', { name: 'Texto', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Texto' })).toBeVisible()
  await page.getByRole('button', { name: 'Código', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Código de barras / QR' })).toBeVisible()

  // Guardar con Ctrl+S y comprobar lo persistido.
  const saved = page.waitForResponse(r => r.request().method() === 'PUT' && /\/api\/v1\/label-templates\//.test(r.url()))
  await page.keyboard.press('Control+s')
  expect((await saved).status()).toBe(200)
  const id = page.url().split('/').at(-2)!
  const tpl = await (await page.request.get(`/api/v1/label-templates/${id}`, { headers: { 'X-Tenant': gid } })).json() as { canvasData: { objects: { type: string, text?: string, format?: string }[] } }
  const types = tpl.canvasData.objects.map(o => o.type.toLowerCase())
  expect(types).toContain('textbox')
  expect(types).toContain('barcode')
  expect(tpl.canvasData.objects.find(o => o.type.toLowerCase() === 'barcode')?.format).toBe('qr')

  // La vista previa del servidor es una imagen PNG.
  await expect(page.getByAltText('Vista previa del servidor')).toBeVisible()

  // Deshacer elimina el último objeto.
  await page.getByRole('button', { name: 'Deshacer' }).click()
  await expect(page.getByRole('heading', { name: 'Código de barras / QR' })).toBeHidden()
})
