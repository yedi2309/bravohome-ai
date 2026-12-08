/**
 * Interpretación de lo que lee un escáner (sección 5.4.4): un QR de
 * BravoHome se traduce a una ruta interna; un EAN-13/UPC abre la búsqueda de
 * producto; cualquier otra cosa se trata como texto de búsqueda. Nunca se
 * navega a un origen distinto del propio (open redirect / phishing por QR).
 */
export type ScanResult =
  | { kind: 'route', path: string, entity: { type: 'asset' | 'item' | 'location', id: string } }
  | { kind: 'product', code: string, format: 'EAN_13' | 'UPC_A' | 'UPC_E' }
  | { kind: 'text', text: string }

const ROUTES: readonly [RegExp, 'asset' | 'item' | 'location', (id: string) => string][] = [
  [/^\/a\/([^/?#]+)\/?$/, 'asset', id => `/assets/${id}`],
  [/^\/assets\/([^/?#]+)\/?$/, 'asset', id => `/assets/${id}`],
  [/^\/item\/([0-9a-f-]{36})(?:\/[a-z]*)?\/?$/i, 'item', id => `/item/${id}`],
  [/^\/location\/([0-9a-f-]{36})(?:\/[a-z]*)?\/?$/i, 'location', id => `/location/${id}`],
]

/** Ruta interna para una URL escaneada, o `null` si no es de este origen. */
export function internalRoute(text: string, origin: string): ScanResult | null {
  let url: URL
  try {
    url = new URL(text.trim(), origin)
  }
  catch {
    return null
  }
  if (url.origin !== new URL(origin).origin) return null
  for (const [re, type, to] of ROUTES) {
    const m = re.exec(url.pathname)
    if (m) {
      const id = decodeURIComponent(m[1]!)
      if (!/^[\w-]{1,64}$/.test(id)) return null
      return { kind: 'route', path: to(id), entity: { type, id } }
    }
  }
  return null
}

/** Dígito de control GTIN (EAN-13, UPC-A). */
export function gtinChecksumOk(code: string): boolean {
  if (!/^\d{8,14}$/.test(code)) return false
  const digits = [...code].map(Number)
  const check = digits.pop()!
  const sum = digits.reverse().reduce((acc, d, i) => acc + d * (i % 2 === 0 ? 3 : 1), 0)
  return (10 - (sum % 10)) % 10 === check
}

/** Expande un UPC-E de 8 dígitos a UPC-A. */
export function upcEtoA(upce: string): string | null {
  if (!/^[01]\d{7}$/.test(upce)) return null
  const [ns, d1, d2, d3, d4, d5, d6, check] = [...upce]
  let body: string
  switch (d6) {
    case '0': case '1': case '2': body = `${d1}${d2}${d6}0000${d3}${d4}${d5}`; break
    case '3': body = `${d1}${d2}${d3}00000${d4}${d5}`; break
    case '4': body = `${d1}${d2}${d3}${d4}00000${d5}`; break
    default: body = `${d1}${d2}${d3}${d4}${d5}0000${d6}`
  }
  return `${ns}${body}${check}`
}

/** Clasifica un texto leído por el escáner. */
export function classifyScan(text: string, origin: string, format?: string): ScanResult {
  const t = text.trim()
  const route = internalRoute(t, origin)
  if (route) return route
  const digits = t.replace(/\s/g, '')
  if ((format === 'EAN_13' || format === undefined) && /^\d{13}$/.test(digits) && gtinChecksumOk(digits)) {
    return { kind: 'product', code: digits, format: 'EAN_13' }
  }
  if ((format === 'UPC_A' || format === undefined) && /^\d{12}$/.test(digits) && gtinChecksumOk(digits)) {
    return { kind: 'product', code: digits, format: 'UPC_A' }
  }
  if (format === 'UPC_E' || (format === undefined && /^[01]\d{7}$/.test(digits))) {
    const a = upcEtoA(digits)
    if (a && gtinChecksumOk(a)) return { kind: 'product', code: a, format: 'UPC_E' }
  }
  return { kind: 'text', text: t.slice(0, 500) }
}

/**
 * Resolución de /assets/:id (sección 5.2): 0 coincidencias -> /home,
 * 1 -> su ficha, N -> rejilla de desambiguación.
 */
export function resolveAssetMatches<T extends { id: string, isLocation: boolean }>(matches: readonly T[]):
  { kind: 'none' } | { kind: 'one', path: string } | { kind: 'many', items: readonly T[] } {
  if (matches.length === 0) return { kind: 'none' }
  if (matches.length === 1) {
    const m = matches[0]!
    return { kind: 'one', path: m.isLocation ? `/location/${m.id}` : `/item/${m.id}` }
  }
  return { kind: 'many', items: matches }
}

/** Ruta de detalle de una entidad. */
export function entityPath(e: { id: string, isLocation: boolean }): string {
  return e.isLocation ? `/location/${e.id}` : `/item/${e.id}`
}
