import { expect, test } from '@playwright/test'
import { createItem, freshCollection, loginAPI, users } from './helpers'

/**
 * Revisión visual (móvil y escritorio): capturas de las vistas principales en
 * Light Glass y Dark Glass, y comprobaciones de maquetación (sin
 * desbordamiento horizontal, dock visible, sin errores de consola ni de CSP).
 */
const PAGES = ['/home', '/search', '/locations', '/tags', '/collection/tools', '/profile', '/label-templates']

test('main views render without overflow, console or CSP errors', async ({ page }, info) => {
  // 7 vistas x 2 temas con capturas a página completa: en CI (Pixel 7) supera los 60 s por defecto.
  test.setTimeout(180_000)
  const errors: string[] = []
  page.on('console', (m) => {
    if (m.type() === 'error') errors.push(m.text())
  })
  page.on('pageerror', e => errors.push(e.message))

  await loginAPI(page, users().owner)
  const { id: gid } = await freshCollection(page)
  for (const name of ['Cafetera italiana', 'Taladro percutor', 'Monitor 27"']) await createItem(page, gid, name, { purchasePrice: 129.9 })

  for (const theme of ['bravohome', 'glassdark']) {
    await page.goto('/home')
    await page.evaluate((th) => {
      const key = 'bravohome/preferences/location'
      const prefs = JSON.parse(localStorage.getItem(key) ?? '{}')
      localStorage.setItem(key, JSON.stringify({ ...prefs, theme: th }))
    }, theme)
    for (const path of PAGES) {
      await page.goto(path)
      await page.waitForLoadState('networkidle')
      await expect(page.locator('main h1').first()).toBeVisible()
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
      expect(overflow, `${path} overflows horizontally`).toBeLessThanOrEqual(1)
      await expect(page.getByRole('navigation', { name: 'Navegación principal' }).first()).toBeAttached()
      await page.screenshot({ path: info.outputPath(`${theme}${path.replace(/\//g, '_')}.png`), fullPage: true })
    }
  }
  expect(errors.filter(e => !/favicon|manifest|sw\.js|service worker/i.test(e))).toEqual([])
})
