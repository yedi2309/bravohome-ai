import { describe, expect, it } from 'vitest'
import { assetIdRange, formatAssetId, isAssetIdQuery, parseAssetId } from './asset-id'

describe('formatAssetId', () => {
  it.each([
    [0, '000-000'],
    [1, '000-001'],
    [42, '000-042'],
    [999_999, '999-999'],
    [1_234_567, '1234-567'],
  ])('formats %i as %s (same as vo.AssetID.String)', (n, want) => {
    expect(formatAssetId(n)).toBe(want)
  })

  it('rejects non integers', () => {
    expect(() => formatAssetId(1.5)).toThrow(RangeError)
  })
})

describe('parseAssetId', () => {
  it.each([
    ['000-001', 1],
    ['1', 1],
    ['#1', 1],
    ['  #000-042 ', 42],
    ['1234-567', 1_234_567],
  ])('parses %s', (input, want) => {
    expect(parseAssetId(input)).toBe(want)
  })

  it.each(['', '#', '-1', '1-', '1--2', '1-2-3', 'abc', '12a', '99999999999999999999'])('rejects %s', (input) => {
    expect(parseAssetId(input)).toBeNull()
  })

  it('round-trips with formatAssetId', () => {
    for (const n of [0, 7, 1000, 123_456, 9_876_543]) {
      expect(parseAssetId(formatAssetId(n))).toBe(n)
    }
  })
})

describe('isAssetIdQuery', () => {
  it('detects #-prefixed searches only', () => {
    expect(isAssetIdQuery('#000-001')).toBe(true)
    expect(isAssetIdQuery('000-001')).toBe(false)
    expect(isAssetIdQuery('#drill')).toBe(false)
  })
})

describe('assetIdRange', () => {
  it('returns an inclusive range', () => {
    expect(assetIdRange(3, 6)).toEqual([3, 4, 5, 6])
  })

  it('caps the label generator at 1000 labels', () => {
    expect(assetIdRange(1, 1000)).toHaveLength(1000)
    expect(() => assetIdRange(1, 1001)).toThrow(/1000/)
  })

  it.each([[0, 5], [5, 4], [1.5, 3]])('rejects invalid range %s..%s', (from, to) => {
    expect(() => assetIdRange(from, to)).toThrow(RangeError)
  })
})
