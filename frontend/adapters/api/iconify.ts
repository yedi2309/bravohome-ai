import { iconifyToSvg, svgDataUrl, type IconifySet } from '../../domain/iconify'

/**
 * Búsqueda en vivo de iconos en api.iconify.design (sección 5.4.5). Solo se
 * consulta la API pública desde el navegador; para usar un icono
 * encontrado, el backend lo descarga con su guardia SSRF y lo sanea
 * (POST /v1/location-icons { iconify }).
 */
export const ICONIFY_API = 'https://api.iconify.design'

const VALID = /^[a-z0-9]+(?:-[a-z0-9]+)*:[a-z0-9]+(?:[-_][a-z0-9]+)*$/
/** Iconos por petición de vista previa (la URL no debe crecer sin límite). */
const PREVIEW_BATCH = 48

/** Colecciones monocromas (el filtro "solo color" de la especificación excluye las multicolor). */
export async function searchIconify(query: string, signal?: AbortSignal, limit = 64): Promise<string[]> {
  const q = query.trim().slice(0, 64)
  if (q.length < 2) return []
  const url = `${ICONIFY_API}/search?query=${encodeURIComponent(q)}&limit=${limit}&palette=false`
  const res = await fetch(url, { signal, credentials: 'omit', referrerPolicy: 'no-referrer' })
  if (!res.ok) return []
  const body = await res.json() as { icons?: unknown }
  return Array.isArray(body.icons) ? body.icons.filter((s): s is string => typeof s === 'string' && VALID.test(s)) : []
}

/** Vistas previas ya descargadas (`prefix:name` → data URL; '' si no existe). */
const previews = new Map<string, string>()

/**
 * Data URLs SVG de las vistas previas. Pide los iconos agrupados por
 * colección a la API JSON (`{prefix}.json?icons=a,b`), una petición por
 * colección en vez de un SVG por icono: el endpoint SVG de Iconify está
 * limitado por IP y 64 imágenes por búsqueda lo agotan (HTTP 429).
 */
export async function iconifyPreviews(icons: string[], signal?: AbortSignal): Promise<Record<string, string>> {
  const byPrefix = new Map<string, string[]>()
  for (const icon of icons) {
    if (!VALID.test(icon) || previews.has(icon)) continue
    const [prefix, name] = icon.split(':') as [string, string]
    byPrefix.set(prefix, [...(byPrefix.get(prefix) ?? []), name])
  }
  const jobs: Promise<void>[] = []
  for (const [prefix, names] of byPrefix) {
    for (let i = 0; i < names.length; i += PREVIEW_BATCH) {
      const batch = names.slice(i, i + PREVIEW_BATCH)
      jobs.push((async () => {
        const url = `${ICONIFY_API}/${encodeURIComponent(prefix)}.json?icons=${batch.map(encodeURIComponent).join(',')}`
        const res = await fetch(url, { signal, credentials: 'omit', referrerPolicy: 'no-referrer' })
        if (!res.ok) return
        const text = await res.text()
        let set: IconifySet = {}
        try {
          set = JSON.parse(text) as IconifySet
        }
        catch {
          // "404" en texto: colección desconocida.
        }
        if (typeof set !== 'object' || set === null) set = {}
        for (const name of batch) {
          const svg = iconifyToSvg(set, name)
          previews.set(`${prefix}:${name}`, svg ? svgDataUrl(svg) : '')
        }
      })().catch((err: unknown) => {
        if ((err as Error)?.name === 'AbortError') throw err
      }))
    }
  }
  await Promise.all(jobs)
  const out: Record<string, string> = {}
  for (const icon of icons) {
    const v = previews.get(icon)
    if (v) out[icon] = v
  }
  return out
}
