/**
 * Búsqueda en vivo de iconos en api.iconify.design (sección 5.4.5). Solo se
 * consulta la búsqueda pública desde el navegador; para usar un icono
 * encontrado, el backend lo descarga con su guardia SSRF y lo sanea
 * (POST /v1/location-icons { iconify }).
 */
export const ICONIFY_API = 'https://api.iconify.design'

/** Colecciones monocromas (el filtro "solo color" de la especificación excluye las multicolor). */
export async function searchIconify(query: string, signal?: AbortSignal, limit = 64): Promise<string[]> {
  const q = query.trim().slice(0, 64)
  if (q.length < 2) return []
  const url = `${ICONIFY_API}/search?query=${encodeURIComponent(q)}&limit=${limit}&palette=false`
  const res = await fetch(url, { signal, credentials: 'omit', referrerPolicy: 'no-referrer' })
  if (!res.ok) return []
  const body = await res.json() as { icons?: unknown }
  const valid = /^[a-z0-9]+(?:-[a-z0-9]+)*:[a-z0-9]+(?:[-_][a-z0-9]+)*$/
  return Array.isArray(body.icons) ? body.icons.filter((s): s is string => typeof s === 'string' && valid.test(s)) : []
}

/** URL del SVG para la vista previa (<img crossorigin>). */
export function iconifySvgUrl(icon: string): string {
  const [prefix, name] = icon.split(':')
  return `${ICONIFY_API}/${encodeURIComponent(prefix ?? '')}/${encodeURIComponent(name ?? '')}.svg`
}
