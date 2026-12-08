import { describe, expect, it } from 'vitest'
import {
  activeFilterCount, assetIdFromHash, defaultSearchState, parseSearchQuery, SEARCH_PARAMS, toEntityQuery, toSearchQuery,
} from './search-query'

const A = '11111111-1111-4111-8111-111111111111'
const B = '22222222-2222-4222-8222-222222222222'

describe('search query <-> URL', () => {
  it('has exactly 14 URL parameters', () => {
    expect(SEARCH_PARAMS).toHaveLength(14)
  })

  it('round-trips a full state through the URL', () => {
    // Arrange
    const s = {
      ...defaultSearchState(), q: 'drill', page: 3, pageSize: 48 as const, tags: [A, B], matchAllTags: true,
      negateTags: true, locations: [A], types: [B], onlyWithPhoto: true, archived: true,
      fields: ['color=red'], orderBy: 'updatedAt' as const, orderDirection: 'desc' as const,
    }
    // Act
    const back = parseSearchQuery(toSearchQuery(s))
    // Assert
    expect(back).toEqual(s)
  })

  it('omits defaults so the URL stays short', () => {
    expect(toSearchQuery(defaultSearchState())).toEqual({})
    expect(toSearchQuery({ ...defaultSearchState(), q: 'x' })).toEqual({ q: 'x' })
  })

  it('discards invalid and hostile values', () => {
    const s = parseSearchQuery({
      page: '-4', pageSize: '1000', tags: ['not-a-uuid', A, A], orderBy: 'password', orderDirection: 'sideways',
      fields: ['=cmd|calc', 'ok=1'], onlyWithPhoto: 'true', onlyWithoutPhoto: 'true',
    })
    expect(s.page).toBe(1)
    expect(s.pageSize).toBe(24)
    expect(s.tags).toEqual([A])
    expect(s.orderBy).toBe('name')
    expect(s.orderDirection).toBe('asc')
    expect(s.fields).toEqual(['ok=1'])
    // Filtros contradictorios: gana "con foto".
    expect(s.onlyWithPhoto).toBe(true)
    expect(s.onlyWithoutPhoto).toBe(false)
  })

  it('accepts comma separated lists and caps their size', () => {
    expect(parseSearchQuery({ tags: `${A},${B}` }).tags).toEqual([A, B])
    const many = Array.from({ length: 80 }, (_, i) => `k${i}=v`)
    expect(parseSearchQuery({ fields: many }).fields).toHaveLength(50)
  })

  it('maps to the API query and counts active filters', () => {
    const s = { ...defaultSearchState(), q: '  lamp ', locations: [A], archived: true }
    expect(toEntityQuery(s)).toMatchObject({ q: 'lamp', parentIds: [A], includeArchived: true, page: 1 })
    expect(activeFilterCount(s)).toBe(2)
  })

  it('reads #assetId jumps from the hash', () => {
    expect(assetIdFromHash('#000-001')).toBe('#000-001')
    expect(assetIdFromHash('#12')).toBe('#12')
    expect(assetIdFromHash('#section')).toBeNull()
  })
})
