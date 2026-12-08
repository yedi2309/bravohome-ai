import { describe, expect, it } from 'vitest'
import { compareDateOnly, dateOnlyFromLocal, daysBetween, formatDateOnly, parseDateOnly, tryParseDateOnly } from './date-only'

describe('parseDateOnly', () => {
  it('parses YYYY-MM-DD', () => {
    expect(parseDateOnly('2024-02-29')).toEqual({ year: 2024, month: 2, day: 29 })
  })

  it('treats "" as the zero date', () => {
    expect(parseDateOnly('')).toBeNull()
  })

  it('takes only the date of an RFC 3339 timestamp (no timezone shift)', () => {
    expect(parseDateOnly('2024-05-01T23:30:00-05:00')).toEqual({ year: 2024, month: 5, day: 1 })
  })

  it.each(['2023-02-29', '2024-13-01', '2024-00-10', '2024-04-31', '24-01-01', '2024/01/01', '0000-01-01', 'x'])('rejects %s', (s) => {
    expect(() => parseDateOnly(s)).toThrow(RangeError)
    expect(tryParseDateOnly(s)).toBeUndefined()
  })
})

describe('formatDateOnly', () => {
  it('round-trips', () => {
    for (const s of ['2024-01-05', '1999-12-31', '0001-01-01']) {
      expect(formatDateOnly(parseDateOnly(s))).toBe(s)
    }
    expect(formatDateOnly(null)).toBe('')
  })
})

describe('date arithmetic', () => {
  it('compares dates and orders the zero date first', () => {
    const a = parseDateOnly('2024-01-01')
    const b = parseDateOnly('2024-01-02')
    expect(compareDateOnly(a, b)).toBeLessThan(0)
    expect(compareDateOnly(b, a)).toBeGreaterThan(0)
    expect(compareDateOnly(a, a)).toBe(0)
    expect(compareDateOnly(null, a)).toBeLessThan(0)
    expect(compareDateOnly(null, null)).toBe(0)
  })

  it('counts calendar days across DST changes', () => {
    expect(daysBetween(parseDateOnly('2024-03-30')!, parseDateOnly('2024-04-01')!)).toBe(2)
    expect(daysBetween(parseDateOnly('2024-12-31')!, parseDateOnly('2024-01-01')!)).toBe(-365)
  })

  it('takes the calendar day in local time', () => {
    expect(dateOnlyFromLocal(new Date(2024, 6, 4, 23, 59))).toEqual({ year: 2024, month: 7, day: 4 })
  })
})
