import { expect, type Page, test } from '@playwright/test'
import { createItem, freshCollection, loginAPI, users } from './helpers'

/**
 * Criterio de aceptación UI/UX Apple Liquid Glass (especificación 9.10),
 * medido con estilos computados en escritorio y móvil, en Light y Dark Glass:
 * fondo mesh-gradient, cristal blur(24px) saturate(180%) con borde especular
 * de 1px, squircles de 24-32px, dock en píldora con cápsula activa iluminada,
 * texto #111111/#FFFFFF, curva cubic-bezier(0.22, 1, 0.36, 1) con scale(1.02)
 * y tema aplicado antes de pintar el <body> (sin FOUC).
 */
const THEMES = [
  { theme: 'bravohome', text: 'rgb(17, 17, 17)' },
  { theme: 'glassdark', text: 'rgb(255, 255, 255)' },
]
const TOGGLE = 'Cambiar entre cristal claro y oscuro'

test.beforeEach(async ({ page }) => {
  // Registra el tema del <html> en el momento en que aparece el <body>.
  await page.addInitScript(() => {
    const w = window as unknown as { __themeAtBody?: string | null }
    const record = () => {
      if (document.body && w.__themeAtBody === undefined) {
        w.__themeAtBody = document.documentElement.getAttribute('data-theme')
        return true
      }
      return false
    }
    if (!record()) {
      const obs = new MutationObserver(() => { if (record()) obs.disconnect() })
      obs.observe(document, { childList: true, subtree: true })
    }
  })
})

for (const { theme, text } of THEMES) {
  test(`Liquid Glass tokens in ${theme}`, async ({ page, isMobile }) => {
    await loginAPI(page, users().owner)
    const { id: gid } = await freshCollection(page)
    await createItem(page, gid, 'Lámpara de cristal', { purchasePrice: 49 })
    await page.goto('/home')
    await expect(page.locator('main h1').first()).toBeVisible()
    // El tema se cambia como lo haría el usuario y se guarda en sus preferencias.
    if (await page.locator('html').getAttribute('data-theme') !== theme) {
      await page.getByRole('switch', { name: TOGGLE }).first().click()
      await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
      await page.waitForLoadState('networkidle')
    }
    await page.reload()
    await expect(page.locator('main h1').first()).toBeVisible()

    // Sin FOUC: el tema ya está en <html> antes de que exista el <body>.
    expect(await page.evaluate(() => (window as unknown as { __themeAtBody?: string }).__themeAtBody)).toBe(theme)

    const s = await page.evaluate(() => {
      const css = (el: Element | null, pseudo?: string) => (el ? getComputedStyle(el, pseudo) : null)
      const nav = [...document.querySelectorAll('nav[aria-label="Navegación principal"]')]
        .find(n => (n as HTMLElement).offsetParent !== null || getComputedStyle(n).position === 'fixed' && n.getBoundingClientRect().width > 0) as HTMLElement | undefined
      const navCss = css(nav ?? null)
      const active = nav?.querySelector('[aria-current="page"]') ?? null
      const radii = [...document.querySelectorAll('main .glass, main .liquid-glass-surface')]
        .map(e => Number.parseFloat(getComputedStyle(e).borderTopLeftRadius))
      const glass = nav ?? null
      const pill = document.querySelector('.liquid-glass-pill, .glass-press')
      return {
        bodyColor: getComputedStyle(document.body).color,
        mesh: css(document.querySelector('.mesh-gradient'), '::before')?.backgroundImage ?? '',
        navBackdrop: navCss ? (navCss.backdropFilter || navCss.getPropertyValue('-webkit-backdrop-filter')) : '',
        navPosition: navCss?.position ?? '',
        navRadius: navCss ? Number.parseFloat(navCss.borderTopLeftRadius) : 0,
        navHeight: nav?.getBoundingClientRect().height ?? 0,
        navWidth: nav?.getBoundingClientRect().width ?? 0,
        activeClass: active?.className ?? '',
        activeShadow: css(active)?.boxShadow ?? 'none',
        squircles: radii.filter(r => r >= 24 && r <= 32).length,
        glassBorder: css(glass)?.borderTopWidth ?? '',
        glassInset: css(glass)?.boxShadow ?? '',
        easing: css(pill)?.transitionTimingFunction ?? '',
      }
    })

    expect(s.bodyColor, 'text contrast colour').toBe(text)
    expect(s.mesh, 'mesh-gradient background').toContain('radial-gradient')
    expect(s.navBackdrop, 'dock glass').toMatch(/blur\(24px\)/)
    expect(s.navBackdrop, 'dock glass').toMatch(/saturate\((1\.8|180%)\)/)
    expect(s.navPosition, 'floating dock').toBe('fixed')
    // Píldora: radio al menos la mitad del lado corto.
    expect(s.navRadius, 'pill dock').toBeGreaterThanOrEqual(Math.min(s.navHeight, s.navWidth) / 2 - 1)
    expect(s.activeClass, 'lit active capsule').toContain('glass-selected')
    expect(s.activeShadow, 'lit active capsule').not.toBe('none')
    expect(s.squircles, 'squircle cards of 24-32px').toBeGreaterThan(0)
    expect(s.glassBorder, 'specular 1px edge').toBe('1px')
    expect(s.glassInset, 'specular highlight').toContain('inset')
    expect(s.easing, 'spring curve').toContain('cubic-bezier(0.22, 1, 0.36, 1)')

    if (!isMobile) {
      // Micro-interacción: scale(1.02) al pasar el puntero.
      const card = page.locator('main .glass-press').first()
      await card.hover()
      // La curva de resorte se asienta en scale(1.02).
      await expect.poll(async () => card.evaluate((e) => {
        const m = /^matrix\(([\d.]+), 0, 0, ([\d.]+)/.exec(getComputedStyle(e).transform)
        return m ? Number(m[1]) : 1
      }), { message: 'hover scale', timeout: 3_000 }).toBeCloseTo(1.02, 3)
    }

    // Conmutación instantánea Light <-> Dark Glass sin recargar.
    const toggle = page.getByRole('switch', { name: TOGGLE }).first()
    await toggle.click()
    const other = theme === 'bravohome' ? 'glassdark' : 'bravohome'
    await expect(page.locator('html')).toHaveAttribute('data-theme', other)
    await expect(toggle).toHaveAttribute('aria-checked', String(other === 'glassdark'))
    await expect(page.locator('body')).toHaveCSS('color', THEMES.find(t => t.theme === other)!.text)
  })
}
