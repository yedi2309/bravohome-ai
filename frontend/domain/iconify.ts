/**
 * Conversión de un icono del formato IconifyJSON (`{prefix}.json?icons=...`)
 * en un documento SVG, como `iconToSVG` de @iconify/utils: sigue los alias,
 * aplica la caja (left/top/width/height), los giros y los volteos.
 *
 * Se usa la API JSON y no `{prefix}/{name}.svg` porque Cloudflare limita por
 * IP el endpoint SVG (HTTP 429) y una sola búsqueda pedía hasta 64 SVG.
 */

export interface IconifyIcon {
  body?: string
  parent?: string
  left?: number
  top?: number
  width?: number
  height?: number
  rotate?: number
  hFlip?: boolean
  vFlip?: boolean
}

export interface IconifySet {
  prefix?: string
  left?: number
  top?: number
  width?: number
  height?: number
  icons?: Record<string, IconifyIcon>
  aliases?: Record<string, IconifyIcon>
}

const MAX_ALIAS_DEPTH = 8

const isNum = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v)

/** Sigue los alias y combina sus propiedades (el hijo sustituye la caja). */
function resolve(set: IconifySet, name: string): IconifyIcon | null {
  const chain: IconifyIcon[] = []
  let current = name
  for (let i = 0; i < MAX_ALIAS_DEPTH; i++) {
    const icon = set.icons?.[current]
    if (icon && typeof icon.body === 'string') {
      const res: IconifyIcon = { ...icon }
      for (let j = chain.length - 1; j >= 0; j--) {
        const a = chain[j]!
        for (const k of ['left', 'top', 'width', 'height'] as const) {
          if (isNum(a[k])) res[k] = a[k]
        }
        res.rotate = ((res.rotate ?? 0) + (a.rotate ?? 0)) % 4
        res.hFlip = !!res.hFlip !== !!a.hFlip
        res.vFlip = !!res.vFlip !== !!a.vFlip
      }
      return res
    }
    const alias = set.aliases?.[current]
    if (!alias?.parent) return null
    chain.push(alias)
    current = alias.parent
  }
  return null
}

/** SVG del icono `name` del conjunto, o null si no está. */
export function iconifyToSvg(set: IconifySet, name: string): string | null {
  const icon = resolve(set, name)
  if (!icon) return null
  const pick = (v: unknown, def: unknown, fallback: number) => (isNum(v) ? v : isNum(def) ? def : fallback)
  let left = pick(icon.left, set.left, 0)
  let top = pick(icon.top, set.top, 0)
  let width = pick(icon.width, set.width, 16)
  let height = pick(icon.height, set.height, 16)
  if (width <= 0 || height <= 0) return null
  const n = (v: number) => String(v === 0 ? 0 : v)

  const tr: string[] = []
  let rotate = (((icon.rotate ?? 0) % 4) + 4) % 4
  if (icon.hFlip && icon.vFlip) {
    rotate = (rotate + 2) % 4
  }
  else if (icon.hFlip) {
    tr.push(`translate(${n(width + left)} ${n(-top)})`, 'scale(-1 1)')
    left = top = 0
  }
  else if (icon.vFlip) {
    tr.push(`translate(${n(-left)} ${n(height + top)})`, 'scale(1 -1)')
    left = top = 0
  }
  if (rotate === 1) {
    const c = n(height / 2 + top)
    tr.unshift(`rotate(90 ${c} ${c})`)
  }
  else if (rotate === 2) {
    tr.unshift(`rotate(180 ${n(width / 2 + left)} ${n(height / 2 + top)})`)
  }
  else if (rotate === 3) {
    const c = n(width / 2 + left)
    tr.unshift(`rotate(-90 ${c} ${c})`)
  }
  if (rotate % 2 === 1) {
    ;[left, top] = [top, left]
    ;[width, height] = [height, width]
  }
  const body = tr.length ? `<g transform="${tr.join(' ')}">${icon.body}</g>` : icon.body!
  return `<svg xmlns="http://www.w3.org/2000/svg" width="1em" height="1em" viewBox="${n(left)} ${n(top)} ${n(width)} ${n(height)}">${body}</svg>`
}

/** Data URL de un SVG para `<img>` (un SVG como imagen no ejecuta scripts). */
export function svgDataUrl(svg: string): string {
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`
}
