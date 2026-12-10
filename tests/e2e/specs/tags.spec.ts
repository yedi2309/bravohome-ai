import { expect, test } from '@playwright/test'
import { freshCollection, loginAPI, users } from './helpers'

interface Tag { id: string, name: string }

/** Crear un artículo con etiquetas nuevas desde el propio selector. */
test('tags typed with commas or semicolons are created and attached at once', async ({ page }) => {
  await loginAPI(page, users().owner)
  const g = await freshCollection(page)
  const existing = await (await page.request.post('/api/v1/tags', { data: { name: 'Cocina' }, headers: { 'X-Tenant': g.id } })).json() as Tag

  await page.goto('/home')
  await page.getByRole('button', { name: 'Nuevo artículo' }).first().click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Nombre').fill('Batidora')
  await dialog.getByRole('combobox', { name: 'Etiquetas' }).click()
  const input = page.getByPlaceholder('Etiquetas separadas por comas')
  // "cocina" ya existe (se reutiliza aunque cambien las mayúsculas); el resto se crea.
  await input.fill('Electrodoméstico, cocina; Regalo,')
  await expect(dialog.getByRole('combobox', { name: 'Etiquetas' })).toContainText('Regalo')
  await input.fill('Garantía')
  await input.press('Enter')
  const combo = dialog.getByRole('combobox', { name: 'Etiquetas' })
  for (const name of ['Electrodoméstico', 'Cocina', 'Regalo', 'Garantía']) await expect(combo).toContainText(name)

  await page.keyboard.press('Escape')
  const created = page.waitForResponse(r => r.url().endsWith('/api/v1/entities') && r.request().method() === 'POST')
  await dialog.getByRole('button', { name: 'Crear', exact: true }).click()
  const item = await (await created).json() as { id: string, tagIds: string[] }

  const tags = await (await page.request.get('/api/v1/tags', { headers: { 'X-Tenant': g.id } })).json() as Tag[]
  // Cada nombre existe una sola vez (la colección trae además sus etiquetas por defecto).
  const mine = ['Cocina', 'Electrodoméstico', 'Garantía', 'Regalo']
  expect(tags.filter(t => mine.includes(t.name)).map(t => t.name).sort()).toEqual(mine)
  const byName = new Map(tags.map(t => [t.name, t.id]))
  expect([...item.tagIds].sort()).toEqual(mine.map(n => byName.get(n)!).sort())
  expect(byName.get('Cocina')).toBe(existing.id)

  // La búsqueda encuentra el artículo por una parte del nombre de una etiqueta.
  const found = await (await page.request.get('/api/v1/entities?q=electrodom', { headers: { 'X-Tenant': g.id } })).json() as { items: { id: string }[] }
  expect(found.items.map(i => i.id)).toEqual([item.id])
})
