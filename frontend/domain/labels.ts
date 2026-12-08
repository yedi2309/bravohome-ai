/**
 * Reglas del editor visual de etiquetas (sección 5.4.3) independientes de
 * Fabric.js: unidades físicas a 96 DPI, placeholders, autoajuste del tamaño
 * de fuente por búsqueda binaria, historial de deshacer de 50 pasos y
 * límites de imágenes embebidas. Las comparte la vista previa del servidor
 * (`labelmaker` en el backend usa la misma lista de placeholders).
 */
export const SCREEN_DPI = 96
export const MM_PER_INCH = 25.4

export type Unit = 'mm' | 'in'

export function toPx(value: number, unit: Unit): number {
  return unit === 'mm' ? (value / MM_PER_INCH) * SCREEN_DPI : value * SCREEN_DPI
}

export function fromPx(px: number, unit: Unit): number {
  return unit === 'mm' ? (px / SCREEN_DPI) * MM_PER_INCH : px / SCREEN_DPI
}

/** Regiones que usan pulgadas (EE. UU., Liberia y Myanmar). */
const IMPERIAL_REGIONS = new Set(['US', 'LR', 'MM'])

/** Unidad por defecto según la región del locale (`useMeasurement`). */
export function detectUnit(locale: string): Unit {
  const region = /[-_]([A-Za-z]{2})\b/.exec(locale)?.[1]?.toUpperCase()
  return region !== undefined && IMPERIAL_REGIONS.has(region) ? 'in' : 'mm'
}

/** Los 17 placeholders (`labeling.Placeholders` en el backend). */
export const PLACEHOLDERS = [
  'name', 'description', 'asset_id', 'serial_number', 'model_number', 'manufacturer', 'location',
  'location_path', 'tags', 'quantity', 'item_count', 'notes', 'item_url', 'location_url', 'asset_url',
  'current_date', 'current_time',
] as const
export type Placeholder = (typeof PLACEHOLDERS)[number]

/** Placeholders `{{x}}` desconocidos en un texto (aviso en el editor). */
export function unknownPlaceholders(text: string): string[] {
  const out = new Set<string>()
  for (const m of text.matchAll(/\{\{\s*([^{}]*?)\s*\}\}/g)) {
    if (!(PLACEHOLDERS as readonly string[]).includes(m[1]!)) out.add(m[1]!)
  }
  return [...out]
}

/** Sustituye placeholders conocidos; los desconocidos quedan tal cual. */
export function fillPlaceholders(text: string, values: Partial<Record<Placeholder, string>>): string {
  return text.replace(/\{\{\s*([a-z_]+)\s*\}\}/g, (all, name: string) =>
    (PLACEHOLDERS as readonly string[]).includes(name) ? values[name as Placeholder] ?? '' : all)
}

export const MIN_FONT = 6
export const MAX_FONT = 72

/**
 * Mayor tamaño de fuente entero en [min, max] con el que el texto cabe en la
 * caja. `fits(size)` mide el texto (en el navegador, con Fabric) y debe ser
 * monótona: si cabe con `s`, cabe con cualquier tamaño menor.
 */
export function autofitFontSize(fits: (size: number) => boolean, min = MIN_FONT, max = MAX_FONT): number {
  let lo = Math.ceil(min)
  let hi = Math.floor(max)
  if (!fits(lo)) return lo
  while (lo < hi) {
    const mid = Math.ceil((lo + hi) / 2)
    if (fits(mid)) lo = mid
    else hi = mid - 1
  }
  return lo
}

export const ZOOM_MIN = 0.25
export const ZOOM_MAX = 4
export const SNAP_MIN = 5
export const SNAP_MAX = 50

export const clampZoom = (z: number) => Math.min(ZOOM_MAX, Math.max(ZOOM_MIN, Number.isFinite(z) ? z : 1))
export const clampSnap = (s: number) => Math.min(SNAP_MAX, Math.max(SNAP_MIN, Math.round(Number.isFinite(s) ? s : 10)))
export const clampFont = (s: number) => Math.min(MAX_FONT, Math.max(MIN_FONT, Math.round(Number.isFinite(s) ? s : 12)))

export function snap(value: number, grid: number): number {
  return Math.round(value / grid) * grid
}

/**
 * Historial de deshacer/rehacer con un máximo de 50 instantáneas. Guarda
 * JSON serializado (inmutable) del lienzo.
 */
export class History {
  private past: string[] = []
  private future: string[] = []

  constructor(private current: string, readonly limit = 50) {}

  get state(): string {
    return this.current
  }

  get canUndo(): boolean {
    return this.past.length > 0
  }

  get canRedo(): boolean {
    return this.future.length > 0
  }

  /** Registra un nuevo estado; descarta el futuro. Ignora estados iguales. */
  push(state: string): void {
    if (state === this.current) return
    this.past.push(this.current)
    if (this.past.length > this.limit) this.past.shift()
    this.current = state
    this.future = []
  }

  undo(): string | null {
    const prev = this.past.pop()
    if (prev === undefined) return null
    this.future.push(this.current)
    this.current = prev
    return prev
  }

  redo(): string | null {
    const next = this.future.pop()
    if (next === undefined) return null
    this.past.push(this.current)
    this.current = next
    return next
  }
}

/** Imágenes embebidas en una plantilla (PNG/JPEG/GIF ≤ 512 KB). */
export const MAX_EMBEDDED_IMAGE_BYTES = 512 * 1024
export const EMBEDDED_IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/gif'] as const

export function checkEmbeddedImage(type: string, size: number): 'ok' | 'type' | 'size' {
  if (!(EMBEDDED_IMAGE_TYPES as readonly string[]).includes(type)) return 'type'
  return size > MAX_EMBEDDED_IMAGE_BYTES ? 'size' : 'ok'
}

/** Import JSON de plantillas: máximo 4 MB (sección 5.2). */
export const MAX_TEMPLATE_IMPORT_BYTES = 4 * 1024 * 1024

/**
 * Aviso de densidad de un código: con menos de 2 puntos de impresora por
 * módulo el lector no distingue las barras.
 */
export function dotsPerModule(widthPx: number, modules: number, dpi: number): number {
  if (modules <= 0) return 0
  const dots = (widthPx / SCREEN_DPI) * dpi
  return dots / modules
}

/** Módulos aproximados de un código (para el aviso de densidad). */
export function estimateModules(format: string, data: string): number {
  const n = data.length
  switch (format) {
    case 'qr': {
      // Versión mínima aproximada en modo byte con corrección M.
      const caps = [14, 26, 42, 62, 84, 106, 122, 152, 180, 213]
      const v = caps.findIndex(c => n <= c)
      return (v === -1 ? 40 : v + 1) * 4 + 17 + 8
    }
    case 'datamatrix': return Math.ceil(Math.sqrt(n * 8)) + 4
    case 'ean13': return 95
    case 'upca': return 95
    case 'code39': return n * 13 + 25
    case 'code93': return n * 9 + 28
    default: return n * 11 + 35 // code128 y similares
  }
}

/** Copias por etiqueta en la impresión por lotes. */
export const clampCopies = (n: number) => Math.min(100, Math.max(1, Math.round(Number.isFinite(n) ? n : 1)))

/** Reordena una lista moviendo `from` a `to` (drag-to-reorder). */
export function move<T>(list: readonly T[], from: number, to: number): T[] {
  const out = [...list]
  if (from < 0 || from >= out.length || to < 0 || to >= out.length) return out
  const [x] = out.splice(from, 1)
  out.splice(to, 0, x!)
  return out
}
