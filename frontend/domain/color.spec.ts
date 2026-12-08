import { describe, expect, it } from 'vitest'
import { contrastRatio, parseHex, parseHslTriplet, readableTextOn, relativeLuminance, toHex } from './color'

describe('parseHex / toHex', () => {
  it('parses 3 and 6 digit colors', () => {
    expect(parseHex('#1B365D')).toEqual({ r: 27, g: 54, b: 93 })
    expect(parseHex('fff')).toEqual({ r: 255, g: 255, b: 255 })
    expect(parseHex('#12')).toBeNull()
    expect(toHex({ r: 27, g: 54, b: 93 })).toBe('#1B365D')
  })
})

describe('parseHslTriplet', () => {
  it.each([
    ['0 0% 100%', '#FFFFFF'],
    ['0 0% 0%', '#000000'],
    ['0 100% 50%', '#FF0000'],
    ['120 100% 25%', '#008000'],
    ['215 55% 24%', '#1C385F'],
  ])('converts %s', (hsl, hex) => {
    expect(toHex(parseHslTriplet(hsl)!)).toBe(hex)
  })

  it('rejects other formats', () => {
    expect(parseHslTriplet('hsl(0, 0%, 0%)')).toBeNull()
  })
})

describe('WCAG contrast', () => {
  it('matches the reference values', () => {
    const black = parseHex('#000')!
    const white = parseHex('#fff')!
    expect(relativeLuminance(white)).toBeCloseTo(1, 5)
    expect(contrastRatio(black, white)).toBeCloseTo(21, 5)
    expect(contrastRatio(parseHex('#777')!, white)).toBeCloseTo(4.48, 2)
  })

  it('chooses readable text for tag colors', () => {
    expect(readableTextOn('#1B365D')).toBe('#FFFFFF')
    expect(readableTextOn('#FFE066')).toBe('#111111')
    expect(readableTextOn('not-a-color')).toBe('#111111')
  })
})
