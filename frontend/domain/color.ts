/**
 * Utilidades de color y contraste WCAG 2.x. Se usan para elegir el texto de
 * las etiquetas de color (sección 5.2, `/tag/:id`) y para verificar que los
 * 31 temas cumplen el contraste mínimo.
 */
export interface Rgb {
  readonly r: number // 0–255
  readonly g: number
  readonly b: number
}

const HEX = /^#?([0-9a-f]{3}|[0-9a-f]{6})$/i

export function parseHex(hex: string): Rgb | null {
  const m = HEX.exec(hex.trim())
  if (!m) return null
  let h = m[1]!
  if (h.length === 3) h = [...h].map(c => c + c).join('')
  const n = Number.parseInt(h, 16)
  return { r: (n >> 16) & 0xff, g: (n >> 8) & 0xff, b: n & 0xff }
}

export function toHex({ r, g, b }: Rgb): string {
  return `#${[r, g, b].map(v => Math.round(v).toString(16).padStart(2, '0')).join('')}`.toUpperCase()
}

const HSL_TRIPLET = /^\s*(-?[\d.]+)(?:deg)?\s+([\d.]+)%\s+([\d.]+)%\s*$/

/**
 * Convierte el formato de las variables de tema ("220 60% 25%", el que usa
 * Tailwind con `hsl(var(--x) / <alpha-value>)`) a RGB.
 */
export function parseHslTriplet(triplet: string): Rgb | null {
  const m = HSL_TRIPLET.exec(triplet)
  if (!m) return null
  const h = (((Number(m[1]) % 360) + 360) % 360) / 360
  const s = Math.min(Number(m[2]), 100) / 100
  const l = Math.min(Number(m[3]), 100) / 100
  if (s === 0) return { r: l * 255, g: l * 255, b: l * 255 }
  const q = l < 0.5 ? l * (1 + s) : l + s - l * s
  const p = 2 * l - q
  const hue = (t: number) => {
    if (t < 0) t += 1
    if (t > 1) t -= 1
    if (t < 1 / 6) return p + (q - p) * 6 * t
    if (t < 1 / 2) return q
    if (t < 2 / 3) return p + (q - p) * (2 / 3 - t) * 6
    return p
  }
  return { r: hue(h + 1 / 3) * 255, g: hue(h) * 255, b: hue(h - 1 / 3) * 255 }
}

/** Luminancia relativa WCAG. */
export function relativeLuminance({ r, g, b }: Rgb): number {
  const ch = (v: number) => {
    const c = v / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * ch(r) + 0.7152 * ch(g) + 0.0722 * ch(b)
}

/** Ratio de contraste WCAG entre dos colores (1–21). */
export function contrastRatio(a: Rgb, b: Rgb): number {
  const la = relativeLuminance(a)
  const lb = relativeLuminance(b)
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05)
}

/** Nivel AA para texto normal. */
export const WCAG_AA = 4.5

export const TEXT_ON_LIGHT = '#111111'
export const TEXT_ON_DARK = '#FFFFFF'

/** Texto (#111111 o #FFFFFF) con más contraste sobre el fondo dado. */
export function readableTextOn(background: string): string {
  const bg = parseHex(background)
  if (bg === null) return TEXT_ON_LIGHT
  const dark = parseHex(TEXT_ON_LIGHT)!
  const light = parseHex(TEXT_ON_DARK)!
  return contrastRatio(bg, dark) >= contrastRatio(bg, light) ? TEXT_ON_LIGHT : TEXT_ON_DARK
}
