/**
 * Fecha de calendario sin hora ni zona, réplica de `vo.DateOnly`. El backend
 * la serializa como "YYYY-MM-DD" y la fecha cero como "". Trabajar con
 * componentes (y no con `Date` local) evita desplazamientos de un día por
 * zona horaria.
 */
export interface DateOnly {
  readonly year: number
  readonly month: number // 1–12
  readonly day: number // 1–31
}

const LAYOUT = /^(\d{4})-(\d{2})-(\d{2})$/

function daysInMonth(year: number, month: number): number {
  return new Date(Date.UTC(year, month, 0)).getUTCDate()
}

/**
 * Acepta "YYYY-MM-DD" o un timestamp RFC 3339 (toma la parte de fecha).
 * "" es la fecha cero y devuelve `null`; un texto inválido lanza RangeError.
 */
export function parseDateOnly(input: string): DateOnly | null {
  if (input === '') return null
  const head = input.length > 10 && input[10] === 'T' ? input.slice(0, 10) : input
  const m = LAYOUT.exec(head)
  if (!m) throw new RangeError(`invalid date: ${input}`)
  const year = Number(m[1])
  const month = Number(m[2])
  const day = Number(m[3])
  if (year < 1 || month < 1 || month > 12 || day < 1 || day > daysInMonth(year, month)) {
    throw new RangeError(`invalid date: ${input}`)
  }
  return { year, month, day }
}

/** Versión que no lanza: `undefined` si el texto no es una fecha válida. */
export function tryParseDateOnly(input: string): DateOnly | null | undefined {
  try {
    return parseDateOnly(input)
  }
  catch {
    return undefined
  }
}

export function formatDateOnly(d: DateOnly | null): string {
  if (d === null) return ''
  const pad = (n: number, w: number) => String(n).padStart(w, '0')
  return `${pad(d.year, 4)}-${pad(d.month, 2)}-${pad(d.day, 2)}`
}

/** Día de calendario de un instante en la zona horaria local del usuario. */
export function dateOnlyFromLocal(t: Date): DateOnly {
  return { year: t.getFullYear(), month: t.getMonth() + 1, day: t.getDate() }
}

/** Compara dos fechas: negativo, 0 o positivo. La fecha cero va primero. */
export function compareDateOnly(a: DateOnly | null, b: DateOnly | null): number {
  if (a === null || b === null) return (a === null ? 0 : 1) - (b === null ? 0 : 1)
  return a.year - b.year || a.month - b.month || a.day - b.day
}

/** Días naturales de `from` a `to` (negativo si `to` es anterior). */
export function daysBetween(from: DateOnly, to: DateOnly): number {
  const ms = Date.UTC(to.year, to.month - 1, to.day) - Date.UTC(from.year, from.month - 1, from.day)
  return Math.round(ms / 86_400_000)
}
