/**
 * Columnas de la vista tabla (sección 5.4.2) y exportación de la selección a
 * CSV o JSON con solo las columnas visibles.
 */
export const ENTITY_COLUMNS = [
  'name', 'assetId', 'location', 'type', 'tags', 'quantity', 'purchasePrice', 'insured', 'archived', 'createdAt', 'updatedAt',
] as const
export type EntityColumn = (typeof ENTITY_COLUMNS)[number]

/** Columnas que no se pueden ocultar ni mover. */
export const PINNED_COLUMNS: readonly EntityColumn[] = ['name']

/** Orden efectivo: el guardado (solo columnas conocidas) y luego el resto. */
export function orderedColumns(saved: readonly string[], all: readonly string[] = ENTITY_COLUMNS): string[] {
  const known = saved.filter((c, i) => all.includes(c) && saved.indexOf(c) === i)
  const rest = all.filter(c => !known.includes(c))
  const order = [...known, ...rest]
  const pinned = order.filter(c => (PINNED_COLUMNS as readonly string[]).includes(c))
  return [...pinned, ...order.filter(c => !pinned.includes(c))]
}

/**
 * Columnas visibles. `fixed` (p. ej. /home) ignora las preferencias y fija
 * las columnas mostradas.
 */
export function visibleColumns(order: readonly string[], hidden: readonly string[], fixed?: readonly string[]): string[] {
  if (fixed) return order.filter(c => fixed.includes(c))
  return order.filter(c => !hidden.includes(c) || (PINNED_COLUMNS as readonly string[]).includes(c))
}

export function toggleHidden(hidden: readonly string[], column: string): string[] {
  if ((PINNED_COLUMNS as readonly string[]).includes(column)) return [...hidden]
  return hidden.includes(column) ? hidden.filter(c => c !== column) : [...hidden, column]
}

/**
 * Celda segura para CSV: entre comillas y neutralizando fórmulas
 * (`=`, `+`, `-`, `@`, tabulador, retorno) con un apóstrofo, como el
 * exportador `BH.*` del backend (OWASP CSV injection).
 */
export function csvCell(value: unknown): string {
  let s = value === null || value === undefined ? '' : Array.isArray(value) ? value.join('; ') : String(value)
  if (/^[=+\-@\t\r]/.test(s)) s = `'${s}`
  return `"${s.replace(/"/g, '""')}"`
}

export function toCsv(columns: readonly string[], rows: readonly Record<string, unknown>[], headers?: Record<string, string>): string {
  const head = columns.map(c => csvCell(headers?.[c] ?? c)).join(',')
  const body = rows.map(r => columns.map(c => csvCell(r[c])).join(','))
  // BOM para que Excel detecte UTF-8.
  return `\uFEFF${[head, ...body].join('\r\n')}\r\n`
}

export function toJson(columns: readonly string[], rows: readonly Record<string, unknown>[]): string {
  return JSON.stringify(rows.map(r => Object.fromEntries(columns.map(c => [c, r[c] ?? null]))), null, 2)
}
