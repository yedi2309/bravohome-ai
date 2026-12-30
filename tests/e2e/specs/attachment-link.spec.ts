import { expect, test } from '@playwright/test'
import { createItem, freshCollection, loginAPI, users } from './helpers'

interface Attachment { id: string, title: string, type: string, mimeType: string }

/** Un enlace externo se guarda como adjunto link/url y se abre con un 302. */
test('an external link is added from the attachments section', async ({ page }) => {
  await loginAPI(page, users().owner)
  const g = await freshCollection(page)
  const item = await createItem(page, g.id, 'Lavadora')

  await page.goto(`/item/${item.id}`)
  await page.getByTestId('attachment-add-link').click()
  const dialog = page.getByRole('dialog', { name: 'Añadir enlace' })
  const add = dialog.getByRole('button', { name: 'Añadir', exact: true })

  // El formulario no se envía con URLs que el backend rechazaría.
  for (const bad of ['fabricante.com/manual', 'javascript:alert(1)', 'https://user:pass@fabricante.com']) {
    await dialog.getByLabel('URL').fill(bad)
    await expect(add).toBeDisabled()
  }

  const url = 'https://fabricante.example/garantia.pdf'
  await dialog.getByLabel('URL').fill(url)
  await dialog.getByLabel('Título').fill('Garantía del fabricante')
  await dialog.getByLabel('Tipo de adjunto').selectOption({ label: 'Garantías' })
  await expect(add).toBeEnabled()
  await add.click()
  await expect(dialog).toBeHidden()

  // Aparece en su grupo con «Abrir enlace» en vez de «Descargar».
  const row = page.getByRole('listitem').filter({ hasText: 'Garantía del fabricante' })
  await expect(row).toBeVisible()
  const open = row.getByRole('link', { name: 'Abrir enlace' })
  await expect(open).toBeVisible()
  await expect(row.getByRole('link', { name: 'Descargar' })).toHaveCount(0)

  // El backend lo guarda como link/url con el tipo elegido y redirige a la URL.
  const entity = await (await page.request.get(`/api/v1/entities/${item.id}`, { headers: { 'X-Tenant': g.id } })).json() as { attachments: Attachment[] }
  const link = entity.attachments.find(a => a.title === 'Garantía del fabricante')
  expect(link).toMatchObject({ type: 'warranty', mimeType: 'link/url' })
  const res = await page.request.get((await open.getAttribute('href'))!, { maxRedirects: 0 })
  expect(res.status()).toBe(302)
  expect(res.headers().location).toBe(url)
})
