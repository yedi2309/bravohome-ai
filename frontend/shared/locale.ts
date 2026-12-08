/**
 * Elige el idioma de la interfaz: el de las preferencias si está disponible,
 * si no el primero del navegador que coincida (por idioma base) y, en último
 * caso, el de reserva.
 */
export function resolveLocale(
  preferred: string | null,
  browser: readonly string[],
  supported: readonly string[],
  fallback: string,
): string {
  const norm = (l: string) => l.toLowerCase().replace('_', '-')
  const sup = supported.map(norm)
  const match = (l: string): string | null => {
    const n = norm(l)
    const exact = sup.indexOf(n)
    if (exact >= 0) return supported[exact]!
    const base = n.split('-')[0]!
    const byBase = sup.findIndex(s => s === base || s.split('-')[0] === base)
    return byBase >= 0 ? supported[byBase]! : null
  }
  for (const candidate of [preferred, ...browser]) {
    if (!candidate) continue
    const m = match(candidate)
    if (m) return m
  }
  return fallback
}
