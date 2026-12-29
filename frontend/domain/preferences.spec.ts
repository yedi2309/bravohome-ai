import { describe, expect, it } from 'vitest'
import { defaultPreferences, sanitizePreferences, threeWayMerge, toSynced } from './preferences'

describe('sanitizePreferences', () => {
  it('returns defaults for garbage', () => {
    for (const v of [null, 42, 'x', [], undefined]) {
      expect(sanitizePreferences(v)).toEqual(defaultPreferences())
    }
  })

  it('keeps valid fields and replaces invalid ones individually', () => {
    const p = sanitizePreferences({
      theme: 'dracula',
      collectionId: 'NOT-A-UUID',
      itemsPerTablePage: 48,
      itemDisplayView: 'table',
      language: 'es-ES',
      tableHiddenColumns: ['name', 3],
      duplicate: { copyMaintenance: true, copyPrefix: 'x'.repeat(500) },
      printer: { tapeWidthMm: 24, density: 9, autoCut: false },
      unknownKey: 'dropped',
    })
    expect(p.theme).toBe('dracula')
    expect(p.collectionId).toBeNull()
    expect(p.itemsPerTablePage).toBe(48)
    expect(p.itemDisplayView).toBe('table')
    expect(p.language).toBe('es-ES')
    expect(p.tableHiddenColumns).toEqual([])
    expect(p.duplicate).toEqual({ ...defaultPreferences().duplicate, copyMaintenance: true })
    expect(p.printer).toEqual({ tapeWidthMm: 24, heightMm: 0, density: 3, autoCut: false })
    expect(p).not.toHaveProperty('unknownKey')
  })

  it('normalizes the collection id', () => {
    expect(sanitizePreferences({ collectionId: 'ABCDEF01-2345-4789-8ABC-DEF012345678' }).collectionId)
      .toBe('abcdef01-2345-4789-8abc-def012345678')
  })

  it('rejects unknown themes and page sizes', () => {
    const p = sanitizePreferences({ theme: 'hacker', itemsPerTablePage: 1000 })
    expect(p.theme).toBe('glassdark')
    expect(p.itemsPerTablePage).toBe(24)
  })
})

describe('toSynced', () => {
  it('drops device-local fields and deep-copies the rest', () => {
    const p = defaultPreferences()
    const s = toSynced(p)
    expect(s).not.toHaveProperty('itemDisplayView')
    expect(s).not.toHaveProperty('shownMultiTabWarning')
    p.duplicate.copyPrefix = 'changed'
    expect(s.duplicate.copyPrefix).toBe('Copy of ')
  })
})

describe('threeWayMerge', () => {
  const base = { theme: 'bravohome', lang: 'es', page: 24, cols: ['a'] }

  it('takes remote changes when local did not change', () => {
    const r = threeWayMerge(base, base, { ...base, theme: 'dracula' })
    expect(r).toEqual({ merged: { ...base, theme: 'dracula' }, conflicts: [], localAhead: false })
  })

  it('keeps local changes and reports that the server is behind', () => {
    const r = threeWayMerge(base, { ...base, page: 96 }, base)
    expect(r.merged.page).toBe(96)
    expect(r.localAhead).toBe(true)
  })

  it('merges disjoint edits field by field', () => {
    const r = threeWayMerge(base, { ...base, page: 96 }, { ...base, theme: 'night' })
    expect(r.merged).toEqual({ ...base, page: 96, theme: 'night' })
    expect(r.conflicts).toEqual([])
  })

  it('resolves true conflicts in favour of local and lists them', () => {
    const r = threeWayMerge(base, { ...base, theme: 'night', cols: ['b'] }, { ...base, theme: 'dracula', cols: ['b'] })
    expect(r.merged.theme).toBe('night')
    expect(r.merged.cols).toEqual(['b'])
    expect(r.conflicts).toEqual(['theme'])
  })

  it('compares nested values structurally', () => {
    const r = threeWayMerge({ o: { a: 1, b: 2 } }, { o: { b: 2, a: 1 } }, { o: { a: 1, b: 3 } })
    expect(r.merged).toEqual({ o: { a: 1, b: 3 } })
  })

  it('handles keys added or removed on one side', () => {
    const r = threeWayMerge<Record<string, unknown>>({ a: 1 }, { a: 1, added: true }, {})
    expect(r.merged).toEqual({ added: true })
  })
})

describe('saved searches', () => {
  it('keeps valid entries only, capped at 20', () => {
    const many = Array.from({ length: 30 }, (_, i) => ({ name: `s${i}`, query: 'q=x' }))
    const p = sanitizePreferences({ savedSearches: [{ name: '', query: 'a' }, { name: 'ok', query: 5 }, ...many] })
    expect(p.savedSearches).toHaveLength(20)
    expect(p.savedSearches[0]).toEqual({ name: 's0', query: 'q=x' })
    expect(sanitizePreferences({ savedSearches: 'nope' }).savedSearches).toEqual([])
  })
})
