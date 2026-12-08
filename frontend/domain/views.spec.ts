import { describe, expect, it } from 'vitest'
import { ArTracker, TtlCache } from './ar-tracker'
import { anyTags, commonTags, planTagChanges, runSequentially } from './bulk'
import type { TreeNode } from './models'
import { classifyScan, entityPath, gtinChecksumOk, internalRoute, resolveAssetMatches, upcEtoA } from './scan'
import { csvCell, orderedColumns, toCsv, toggleHidden, toJson, visibleColumns } from './table'
import { decodeExpanded, encodeExpanded, expandableIds, filterTree, fold, nodeHash } from './tree-state'

const node = (id: string, name: string, children: TreeNode[] = [], isLocation = true): TreeNode =>
  ({ id, name, icon: '', isLocation, children })

const ID1 = 'aaaaaaaa-0000-4000-8000-000000000001'
const ID2 = 'bbbbbbbb-0000-4000-8000-000000000002'
const ID3 = 'cccccccc-0000-4000-8000-000000000003'
const tree = [node(ID1, 'Casa', [node(ID2, 'Cocina', [node(ID3, 'Cajón', [], false)])])]

describe('tree state (/locations)', () => {
  it('encodes expanded nodes as 8-char hashes and decodes them back', () => {
    expect(nodeHash(ID1)).toBe('aaaaaaaa')
    const hash = encodeExpanded([ID2, ID1, ID1])
    expect(hash).toBe('aaaaaaaa.bbbbbbbb')
    expect(decodeExpanded(`#${hash}`, tree)).toEqual(new Set([ID1, ID2]))
  })

  it('ignores garbage in the fragment', () => {
    expect(decodeExpanded('#<script>.zz.12', tree).size).toBe(0)
  })

  it('lists expandable nodes and filters ignoring accents', () => {
    expect(expandableIds(tree)).toEqual([ID1, ID2])
    expect(filterTree(tree, 'cajon')[0]!.children[0]!.children[0]!.id).toBe(ID3)
    expect(filterTree(tree, 'zzz')).toEqual([])
    expect(fold(' Ñandú ')).toBe('nandu')
  })
})

describe('bulk actions', () => {
  const items = [{ id: '1', tagIds: ['a', 'b'] }, { id: '2', tagIds: ['b', 'c'] }]

  it('computes intersection and union of tags', () => {
    expect(commonTags(items)).toEqual(['b'])
    expect(anyTags(items).sort()).toEqual(['a', 'b', 'c'])
    expect(commonTags([])).toEqual([])
  })

  it('plans only the changes that modify an entity', () => {
    expect(planTagChanges(items, ['a'], [])).toEqual([{ id: '2', tagIds: ['b', 'c', 'a'] }])
    expect(planTagChanges(items, [], ['b'])).toEqual([{ id: '1', tagIds: ['a'] }, { id: '2', tagIds: ['c'] }])
  })

  it('runs tasks strictly one after another and keeps going after failures', async () => {
    let running = 0
    let maxRunning = 0
    const order: string[] = []
    const res = await runSequentially(['x', 'y', 'z'], s => s, async (s) => {
      running++
      maxRunning = Math.max(maxRunning, running)
      await new Promise(r => setTimeout(r, 1))
      order.push(s)
      running--
      if (s === 'y') throw new Error('boom')
    })
    expect(maxRunning).toBe(1)
    expect(order).toEqual(['x', 'y', 'z'])
    expect(res).toEqual({ done: 3, failed: ['y'], total: 3 })
  })
})

describe('scanner results', () => {
  const origin = 'https://inventory.example'

  it('maps same-origin QR URLs to internal routes', () => {
    expect(internalRoute(`${origin}/a/000-001`, origin)).toMatchObject({ path: '/assets/000-001' })
    expect(internalRoute(`${origin}/item/${ID1}`, origin)).toMatchObject({ path: `/item/${ID1}`, entity: { type: 'item' } })
    expect(internalRoute(`/location/${ID2}/edit`, origin)).toMatchObject({ path: `/location/${ID2}` })
  })

  it('never follows other origins (QR phishing)', () => {
    expect(internalRoute(`https://evil.example/item/${ID1}`, origin)).toBeNull()
    expect(internalRoute('javascript:alert(1)', origin)).toBeNull()
    expect(classifyScan('https://evil.example/a/1', origin).kind).toBe('text')
  })

  it('validates GTIN check digits and expands UPC-E', () => {
    expect(gtinChecksumOk('4006381333931')).toBe(true)
    expect(gtinChecksumOk('4006381333932')).toBe(false)
    expect(upcEtoA('04252614')).toBe('042100005264')
    expect(classifyScan('4006381333931', origin)).toEqual({ kind: 'product', code: '4006381333931', format: 'EAN_13' })
    expect(classifyScan('036000291452', origin, 'UPC_A')).toMatchObject({ kind: 'product', format: 'UPC_A' })
    expect(classifyScan('hello', origin)).toEqual({ kind: 'text', text: 'hello' })
  })

  it('resolves asset matches: 0 -> home, 1 -> detail, N -> grid', () => {
    expect(resolveAssetMatches([])).toEqual({ kind: 'none' })
    expect(resolveAssetMatches([{ id: 'x', isLocation: true }])).toEqual({ kind: 'one', path: '/location/x' })
    expect(resolveAssetMatches([{ id: 'x', isLocation: false }, { id: 'y', isLocation: false }]).kind).toBe('many')
    expect(entityPath({ id: 'z', isLocation: false })).toBe('/item/z')
  })
})

describe('table columns and export', () => {
  it('keeps saved order, appends new columns and pins name first', () => {
    const order = orderedColumns(['tags', 'name', 'bogus', 'tags'], ['name', 'tags', 'quantity'])
    expect(order).toEqual(['name', 'tags', 'quantity'])
    expect(visibleColumns(order, ['tags', 'name'])).toEqual(['name', 'quantity'])
    expect(visibleColumns(order, [], ['quantity', 'name'])).toEqual(['name', 'quantity'])
    expect(toggleHidden([], 'name')).toEqual([])
    expect(toggleHidden(['tags'], 'tags')).toEqual([])
  })

  it('neutralises CSV formulas and escapes quotes', () => {
    expect(csvCell('=HYPERLINK("x")')).toBe('"\'=HYPERLINK(""x"")"')
    expect(csvCell('-5')).toBe('"\'-5"')
    expect(csvCell(['a', 'b'])).toBe('"a; b"')
    expect(csvCell(null)).toBe('""')
  })

  it('exports only the visible columns', () => {
    const rows = [{ name: 'Drill', quantity: 2, secret: 'x' }]
    expect(toCsv(['name', 'quantity'], rows)).toBe('﻿"name","quantity"\r\n"Drill","2"\r\n')
    expect(JSON.parse(toJson(['name'], rows))).toEqual([{ name: 'Drill' }])
  })
})

describe('AR tracker', () => {
  const quad = (x: number) => [{ x, y: 0 }, { x: x + 10, y: 0 }, { x: x + 10, y: 10 }, { x, y: 10 }] as const

  it('smooths corners with LERP and projects a matrix3d', () => {
    const t = new ArTracker(100, 50)
    t.update([{ value: 'a', corners: quad(0) }], 0)
    const [card] = t.update([{ value: 'a', corners: quad(10) }], 50)
    expect(card!.corners[0].x).toBeCloseTo(6) // 0 + (10 - 0) * 0.6
    expect(card!.transform).toMatch(/^matrix3d\(/)
  })

  it('evicts cards unseen for 1.5 s and caps them at 10', () => {
    const t = new ArTracker(100, 50)
    t.update(Array.from({ length: 12 }, (_, i) => ({ value: `q${i}`, corners: quad(i * 20) })), 0)
    expect(t.size).toBe(10)
    t.update([{ value: 'q0', corners: quad(0) }], 1000)
    expect(t.update([], 2000).map(c => c.value)).toEqual(['q0'])
  })

  it('caches entities for 60 s', () => {
    const c = new TtlCache<string>(60_000)
    c.set('k', 'v', 0)
    expect(c.get('k', 59_999)).toBe('v')
    expect(c.get('k', 60_001)).toBeUndefined()
  })
})
