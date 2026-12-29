import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import { WCAG_AA, contrastRatio, parseHslTriplet, relativeLuminance } from '../domain/color'
import { DARK_GLASS, DEFAULT_THEME, LIGHT_GLASS, THEMES } from '../domain/themes'

/**
 * Los 31 temas viven en tres sitios que no pueden importarse entre sí
 * (domain/themes.ts, ui/assets/css/themes.css y public/set-theme.js). Este
 * test los mantiene sincronizados y verifica el contraste WCAG AA de cada
 * tema, incluidos los 29 HSL opcionales.
 */
const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const css = readFileSync(resolve(ROOT, 'ui/assets/css/themes.css'), 'utf8')
const setTheme = readFileSync(resolve(ROOT, 'public/set-theme.js'), 'utf8')

const REQUIRED = [
  'background', 'foreground', 'primary', 'primary-foreground', 'secondary', 'secondary-foreground',
  'accent', 'accent-foreground', 'muted', 'muted-foreground', 'border',
] as const

function blocks(selector: RegExp): Map<string, Record<string, string>> {
  const out = new Map<string, Record<string, string>>()
  for (const m of css.matchAll(new RegExp(`${selector.source}\\s*\\{([^}]*)\\}`, 'g'))) {
    const vars: Record<string, string> = {}
    for (const v of m[2]!.matchAll(/--([\w-]+):\s*([^;]+);/g)) vars[v[1]!] = v[2]!.trim()
    out.set(m[1]!, vars)
  }
  return out
}

const themeBlocks = blocks(/\[data-theme="([\w-]+)"\]/)
const rootDefaults = blocks(/(:root(?:\.dark)?)/)

function jsArray(name: string): string[] {
  const m = new RegExp(`var ${name} = \\[([^\\]]*)\\]`).exec(setTheme)
  return m ? [...m[1]!.matchAll(/'([\w-]+)'/g)].map(x => x[1]!) : []
}

describe('theme catalogue', () => {
  it('has Light Glass, Dark Glass and 29 HSL themes', () => {
    expect(THEMES).toHaveLength(31)
    expect(new Set(THEMES.map(t => t.id)).size).toBe(31)
    expect(DEFAULT_THEME).toBe(DARK_GLASS)
    expect(THEMES.find(t => t.id === DARK_GLASS)?.dark).toBe(true)
    expect(THEMES.find(t => t.id === LIGHT_GLASS)?.dark).toBe(false)
  })

  it('themes.css defines exactly the catalogue', () => {
    expect([...themeBlocks.keys()].sort()).toEqual(THEMES.map(t => t.id).sort())
  })

  it('set-theme.js knows every theme and which ones are dark', () => {
    expect(jsArray('THEMES').sort()).toEqual(THEMES.map(t => t.id).sort())
    expect(jsArray('DARK').sort()).toEqual(THEMES.filter(t => t.dark).map(t => t.id).sort())
    expect(setTheme).toContain("'bravohome/preferences/location'")
    expect(setTheme).toContain(`var DEFAULT_THEME = '${DEFAULT_THEME}';`)
  })
})

describe.each(THEMES.map(t => [t.id, t] as const))('theme %s', (id, info) => {
  const vars = themeBlocks.get(id) ?? {}
  const color = (name: string) => {
    const rgb = parseHslTriplet(vars[name] ?? '')
    if (!rgb) throw new Error(`${id}: --${name} is not an "H S% L%" triplet: ${vars[name]}`)
    return rgb
  }

  it('defines every base token as an HSL triplet', () => {
    for (const name of REQUIRED) expect(() => color(name)).not.toThrow()
  })

  it.each([
    ['foreground', 'background'],
    ['primary-foreground', 'primary'],
    ['secondary-foreground', 'secondary'],
    ['accent-foreground', 'accent'],
    ['muted-foreground', 'background'],
    ['muted-foreground', 'muted'],
  ])('%s on %s meets WCAG AA', (fg, bg) => {
    expect(contrastRatio(color(fg), color(bg))).toBeGreaterThanOrEqual(WCAG_AA)
  })

  it('destructive colors meet WCAG AA', () => {
    const defaults = rootDefaults.get(info.dark ? ':root.dark' : ':root')!
    const d = parseHslTriplet(defaults.destructive!)!
    const dfg = parseHslTriplet(defaults['destructive-foreground']!)!
    expect(contrastRatio(dfg, d)).toBeGreaterThanOrEqual(WCAG_AA)
  })

  it(`is declared ${info.dark ? 'dark' : 'light'} consistently with its background`, () => {
    const l = relativeLuminance(color('background'))
    if (info.dark) expect(l).toBeLessThan(0.2)
    else expect(l).toBeGreaterThan(0.4)
  })
})

describe('Light/Dark Glass primary text (section 5.5)', () => {
  it('uses #111111 on Light Glass and #FFFFFF on Dark Glass', () => {
    expect(themeBlocks.get('bravohome')?.foreground).toBe('0 0% 6.7%')
    expect(themeBlocks.get('glassdark')?.foreground).toBe('0 0% 100%')
  })
})
