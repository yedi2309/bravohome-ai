/**
 * Asset ID: identificador numérico legible de una entidad dentro de su
 * colección. Réplica de `vo.AssetID` (backend/internal/domain/vo/assetid.go):
 * al menos 6 dígitos y un guion antes de los tres últimos
 * (1 -> "000-001", 1234567 -> "1234-567"). 0 significa "sin asignar".
 */
export type AssetId = number & { readonly __brand: 'AssetId' }

/** Mayor entero que el backend admite (int64 acotado a lo seguro en JS). */
export const MAX_ASSET_ID = Number.MAX_SAFE_INTEGER

const DIGITS = /^\d+$/

/**
 * Acepta "000-001", "1" o "#1" (forma de búsqueda). Devuelve `null` si el
 * texto no es un Asset ID válido.
 */
export function parseAssetId(input: string): AssetId | null {
  let s = input.trim()
  if (s.startsWith('#')) s = s.slice(1)
  if (s === '') return null
  const dashes = s.split('-').length - 1
  if (dashes > 1 || s.startsWith('-') || s.endsWith('-')) return null
  const digits = s.replace('-', '')
  if (!DIGITS.test(digits)) return null
  const n = Number(digits)
  if (!Number.isSafeInteger(n)) return null
  return n as AssetId
}

/** Forma guionada de un Asset ID ("000-001"). */
export function formatAssetId(id: number): string {
  if (!Number.isSafeInteger(id)) throw new RangeError(`invalid asset id: ${id}`)
  if (id < 0) return `-${formatAssetId(-id)}`
  const s = String(id).padStart(6, '0')
  return `${s.slice(0, -3)}-${s.slice(-3)}`
}

/** Indica si el texto de búsqueda es una consulta por Asset ID (`#123`). */
export function isAssetIdQuery(query: string): boolean {
  const q = query.trim()
  return q.startsWith('#') && parseAssetId(q) !== null
}

/** Rango inclusivo de Asset IDs para el generador de etiquetas (1–1000). */
export function assetIdRange(from: number, to: number, max = 1000): AssetId[] {
  if (!Number.isSafeInteger(from) || !Number.isSafeInteger(to) || from < 1 || to < from) {
    throw new RangeError('invalid asset id range')
  }
  if (to - from + 1 > max) throw new RangeError(`range exceeds ${max} labels`)
  return Array.from({ length: to - from + 1 }, (_, i) => (from + i) as AssetId)
}
