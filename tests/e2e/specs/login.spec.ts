import { expect, test } from '@playwright/test'
import { loginUI, users } from './helpers'

/** HU login (RF-01/RF-02): acceso, error genérico, ruta protegida y cierre de sesión. */
test.describe('login', () => {
  test('a registered user signs in, lands on /home and signs out', async ({ page }) => {
    const u = users().owner
    await page.goto('/')
    await loginUI(page, u)

    await expect(page.getByRole('heading', { level: 1 })).toContainText('E2E')
    await expect(page.getByText('Artículos').first()).toBeVisible()
    // Cookie de sesión HttpOnly: la SPA no puede leer el token.
    const cookies = await page.context().cookies()
    expect(cookies.find(c => c.name === 'bh.auth.token')?.httpOnly).toBe(true)

    await page.getByRole('button', { name: 'Menú de usuario' }).click()
    await page.getByRole('menuitem', { name: 'Cerrar sesión' }).click()
    await expect(page).toHaveURL(/\/$/)
    await page.goto('/home')
    await expect(page).toHaveURL(/\/$/)
  })

  test('wrong credentials show a generic error and stay on the login page', async ({ page }) => {
    const u = users().member
    await page.goto('/')
    await page.getByLabel('Correo electrónico').fill(u.email)
    await page.getByLabel('Contraseña', { exact: true }).fill('definitely-not-the-password')
    await page.getByTestId('auth-submit').click()
    await expect(page.getByTestId('auth-error')).toBeVisible()
    await expect(page).toHaveURL(/\/$/)
  })

  test('protected routes redirect to login and come back after it', async ({ page }) => {
    await page.goto('/tags')
    await expect(page).toHaveURL(/\/$/)
    await loginUI(page, users().owner, /\/tags$/)
  })
})
