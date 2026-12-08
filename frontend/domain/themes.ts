/**
 * Catálogo de temas (sección 5.4.7): Light Glass (`bravohome`, por defecto),
 * Dark Glass (`glassdark`) y 29 temas HSL opcionales. Los tokens de cada tema
 * viven en `ui/assets/css/themes.css` ([data-theme="id"]) y
 * `public/set-theme.js` aplica el guardado antes del montaje; un test
 * comprueba que los tres coinciden.
 */
export interface ThemeInfo {
  readonly id: string
  readonly label: string
  readonly dark: boolean
}

export const LIGHT_GLASS = 'bravohome'
export const DARK_GLASS = 'glassdark'
export const DEFAULT_THEME = LIGHT_GLASS

export const THEMES: readonly ThemeInfo[] = [
  { id: 'bravohome', label: 'Light Glass', dark: false },
  { id: 'glassdark', label: 'Dark Glass', dark: true },
  { id: 'light', label: 'Light', dark: false },
  { id: 'dark', label: 'Dark', dark: true },
  { id: 'cupcake', label: 'Cupcake', dark: false },
  { id: 'bumblebee', label: 'Bumblebee', dark: false },
  { id: 'emerald', label: 'Emerald', dark: false },
  { id: 'corporate', label: 'Corporate', dark: false },
  { id: 'synthwave', label: 'Synthwave', dark: true },
  { id: 'retro', label: 'Retro', dark: false },
  { id: 'cyberpunk', label: 'Cyberpunk', dark: false },
  { id: 'valentine', label: 'Valentine', dark: false },
  { id: 'halloween', label: 'Halloween', dark: true },
  { id: 'garden', label: 'Garden', dark: false },
  { id: 'forest', label: 'Forest', dark: true },
  { id: 'aqua', label: 'Aqua', dark: true },
  { id: 'lofi', label: 'Lo-Fi', dark: false },
  { id: 'pastel', label: 'Pastel', dark: false },
  { id: 'fantasy', label: 'Fantasy', dark: false },
  { id: 'wireframe', label: 'Wireframe', dark: false },
  { id: 'black', label: 'Black', dark: true },
  { id: 'luxury', label: 'Luxury', dark: true },
  { id: 'dracula', label: 'Dracula', dark: true },
  { id: 'cmyk', label: 'CMYK', dark: false },
  { id: 'autumn', label: 'Autumn', dark: false },
  { id: 'business', label: 'Business', dark: true },
  { id: 'acid', label: 'Acid', dark: false },
  { id: 'lemonade', label: 'Lemonade', dark: false },
  { id: 'night', label: 'Night', dark: true },
  { id: 'coffee', label: 'Coffee', dark: true },
  { id: 'winter', label: 'Winter', dark: false },
]

const BY_ID = new Map(THEMES.map(t => [t.id, t]))

export function isTheme(id: unknown): id is string {
  return typeof id === 'string' && BY_ID.has(id)
}

export function themeInfo(id: string): ThemeInfo {
  return BY_ID.get(id) ?? BY_ID.get(DEFAULT_THEME)!
}

/**
 * Conmutador de un clic Light Glass / Dark Glass: desde cualquier tema claro
 * pasa a Dark Glass y desde cualquier oscuro a Light Glass.
 */
export function toggleGlass(current: string): string {
  return themeInfo(current).dark ? LIGHT_GLASS : DARK_GLASS
}
