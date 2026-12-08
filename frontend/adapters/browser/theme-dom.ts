import { themeInfo } from '../../domain/themes'

/**
 * Aplica un tema al documento: `data-theme` selecciona los tokens CSS y la
 * clase `dark` activa las variantes oscuras de Tailwind. Es lo mismo que
 * hace public/set-theme.js antes del montaje, para que no haya parpadeo.
 */
export function applyTheme(id: string, root: HTMLElement | undefined = globalThis.document?.documentElement): void {
  if (!root) return
  const t = themeInfo(id)
  root.dataset.theme = t.id
  root.classList.toggle('dark', t.dark)
  root.style.colorScheme = t.dark ? 'dark' : 'light'
}
