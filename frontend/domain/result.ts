/**
 * Resultado de una validación de dominio. `field` y `message` siguen el
 * formato de error uniforme del backend (`{"error": ..., "fields": {...}}`)
 * para que la UI muestre igual los errores locales y los del servidor.
 */
export type Validation =
  | { ok: true }
  | { ok: false, field: string, message: string }

export const valid: Validation = { ok: true }

export function invalid(field: string, message: string): Validation {
  return { ok: false, field, message }
}
