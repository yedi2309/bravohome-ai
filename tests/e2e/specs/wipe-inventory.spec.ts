import { expect, test } from '@playwright/test'
import { countItems, createItem, freshCollection, loginAPI, useCollection, users } from './helpers'

/** HU Danger Zone (RF-24): vaciar el inventario exige confirmar escribiendo el nombre. */
test('wipe inventory deletes every item after typed confirmation', async ({ page }) => {
  await loginAPI(page, users().owner)
  const g = await freshCollection(page)
  for (const name of ['Lámpara', 'Silla', 'Router']) await createItem(page, g.id, name)
  expect(await countItems(page, g.id)).toBe(3)

  await page.goto('/collection/tools')
  const zone = page.getByTestId('danger-zone')
  await expect(zone).toBeVisible()
  await zone.getByText('También etiquetas').click()
  await page.getByTestId('wipe-inventory').click()

  // El botón queda deshabilitado hasta escribir el nombre de la colección.
  const ok = page.getByTestId('confirm-ok')
  await expect(ok).toBeDisabled()
  await page.getByTestId('confirm-input').fill('nombre equivocado')
  await expect(ok).toBeDisabled()
  await page.getByTestId('confirm-input').fill(g.name)
  await expect(ok).toBeEnabled()
  const wiped = page.waitForResponse(r => r.url().endsWith('/api/v1/actions/wipe-inventory'))
  await ok.click()
  expect((await wiped).status()).toBe(200)

  await expect(page.getByText(/Inventario vaciado/)).toBeVisible()
  expect(await countItems(page, g.id)).toBe(0)
  const tags = await (await page.request.get('/api/v1/tags', { headers: { 'X-Tenant': g.id } })).json() as unknown[]
  expect(tags).toHaveLength(0)
})

test('a member who is not the owner cannot see the Danger Zone', async ({ page, browser }) => {
  await loginAPI(page, users().owner)
  const g = await freshCollection(page)
  const inv = await (await page.request.post('/api/v1/groups/invitations', { data: { uses: 1, expiresAt: new Date(Date.now() + 86_400_000).toISOString() }, headers: { 'X-Tenant': g.id } })).json() as { token: string }

  const ctx = await browser.newContext()
  const p2 = await ctx.newPage()
  await loginAPI(p2, users().member)
  const join = await p2.request.post(`/api/v1/groups/invitations/${encodeURIComponent(inv.token)}`)
  expect(join.ok(), await join.text()).toBeTruthy()
  await useCollection(p2, g.id)
  await p2.goto('/collection/tools')
  await expect(p2.getByRole('heading', { name: 'Herramientas', level: 1 })).toBeVisible()
  await expect(p2.getByTestId('danger-zone')).toHaveCount(0)
  // Y el backend lo rechaza aunque se llame directamente (defensa en profundidad).
  const direct = await p2.request.post('/api/v1/actions/wipe-inventory', { data: {}, headers: { 'X-Tenant': g.id } })
  expect(direct.status()).toBe(403)
  await ctx.close()
})
