import { describe, expect, it } from 'vitest'
import { codePointLength, passwordStrength, validateEmail, validatePassword } from './password'

describe('validatePassword (NIST SP 800-63B, same rules as the backend)', () => {
  it('accepts a 12 character passphrase with spaces and no composition rules', () => {
    expect(validatePassword('correct horse')).toEqual({ ok: true })
  })

  it.each([
    ['short', 'must be at least 12 characters'],
    ['a'.repeat(129), 'must be at most 128 characters'],
    ['            ', 'must not be only whitespace'],
    ['aaaaaaaaaaaaaaa', 'must not repeat a single character'],
    ['tab\tinside-password', 'must not contain control characters'],
  ])('rejects %j', (pw, message) => {
    expect(validatePassword(pw)).toEqual({ ok: false, field: 'password', message })
  })

  it('counts Unicode code points, not UTF-16 units', () => {
    const emoji = '🔐🏠'.repeat(6)
    expect(emoji.length).toBe(24)
    expect(codePointLength(emoji)).toBe(12)
    expect(validatePassword(emoji).ok).toBe(true)
    expect(validatePassword('🔐🏠'.repeat(5) + '🔐').ok).toBe(false)
  })

  it('accepts exactly 128 characters', () => {
    expect(validatePassword('ab'.repeat(64)).ok).toBe(true)
  })

  it('rejects the account email, its local part or the name', () => {
    const ctx = { email: 'Ada.Lovelace@example.com', name: 'Ada Lovelace Byron' }
    expect(validatePassword('ada.lovelace@example.com', ctx).ok).toBe(false)
    expect(validatePassword('ADA.LOVELACE', ctx).ok).toBe(false) // parte local, sin distinguir mayúsculas
    expect(validatePassword('adalovelacebyron', ctx).ok).toBe(false)
    expect(validatePassword('ada lovelace byron', ctx).ok).toBe(false)
    expect(validatePassword('ada.lovelace!', ctx).ok).toBe(true)
  })
})

describe('passwordStrength', () => {
  it('grows with length', () => {
    expect(passwordStrength('short')).toBe(0)
    expect(passwordStrength('abcdefghijkl')).toBeGreaterThanOrEqual(1)
    expect(passwordStrength('the quick brown fox jumps')).toBe(4)
  })
})

describe('validateEmail', () => {
  it.each(['a@b.co', ' user@example.com '])('accepts %j', (e) => {
    expect(validateEmail(e).ok).toBe(true)
  })

  it.each(['', 'nope', 'a@b', 'a b@c.d', `${'a'.repeat(250)}@b.co`])('rejects %j', (e) => {
    expect(validateEmail(e).ok).toBe(false)
  })
})
