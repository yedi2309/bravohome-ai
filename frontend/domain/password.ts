import { invalid, valid, type Validation } from './result'

/**
 * Política de contraseñas NIST SP 800-63B, réplica de
 * `identity.ValidatePassword` (backend): 12–128 caracteres Unicode, se admiten
 * espacios (passphrases), sin reglas de composición. La UI valida antes de
 * enviar, pero el backend es quien decide.
 */
export const MIN_PASSWORD_LENGTH = 12
export const MAX_PASSWORD_LENGTH = 128

/** Longitud en puntos de código (no en unidades UTF-16). */
export function codePointLength(s: string): number {
  return [...s].length
}

// eslint-disable-next-line no-control-regex
const CONTROL = /[\u0000-\u001F\u007F-\u009F]/

function contextWords(email: string, name: string): string[] {
  const words: string[] = []
  const e = email.trim().toLowerCase()
  if (e !== '') {
    words.push(e)
    const at = e.lastIndexOf('@')
    if (at > 0) words.push(e.slice(0, at))
  }
  const n = name.trim().toLowerCase()
  if (n !== '') words.push(n, n.replaceAll(' ', ''))
  return words
}

export function validatePassword(password: string, context: { email?: string, name?: string } = {}): Validation {
  const n = codePointLength(password)
  if (n < MIN_PASSWORD_LENGTH) return invalid('password', 'must be at least 12 characters')
  if (n > MAX_PASSWORD_LENGTH) return invalid('password', 'must be at most 128 characters')
  if (CONTROL.test(password)) return invalid('password', 'must not contain control characters')
  if (password.trim() === '') return invalid('password', 'must not be only whitespace')
  const chars = [...password]
  if (chars.every(c => c === chars[0])) return invalid('password', 'must not repeat a single character')
  const lower = password.toLowerCase()
  if (contextWords(context.email ?? '', context.name ?? '').includes(lower)) {
    return invalid('password', 'must not match your email or name')
  }
  return valid
}

/**
 * Indicador orientativo de fortaleza (0–4) para la barra del formulario.
 * Premia la longitud, como recomienda NIST, sin exigir composición.
 */
export function passwordStrength(password: string): 0 | 1 | 2 | 3 | 4 {
  const n = codePointLength(password)
  if (n < MIN_PASSWORD_LENGTH) return 0
  const distinct = new Set(password.toLowerCase()).size
  let score = 1
  if (n >= 16) score++
  if (n >= 20) score++
  if (distinct >= 10) score++
  return Math.min(score, 4) as 0 | 1 | 2 | 3 | 4
}

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

/** Validación sintáctica mínima; el backend normaliza y valida de verdad. */
export function validateEmail(email: string): Validation {
  const e = email.trim()
  if (e === '') return invalid('email', 'is required')
  if (e.length > 254 || !EMAIL.test(e)) return invalid('email', 'must be a valid email')
  return valid
}
