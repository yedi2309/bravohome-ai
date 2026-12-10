import { describe, expect, it } from 'vitest'
import { ancestors, checkPlacement, findTagByName, parentMap, splitTagInput, subtreeHeight, validateTagColor, validParents, withAncestors } from './tags'

// a > b > c > d   (profundidad 4)   e (raíz)   f > g
const tree = parentMap([
  { id: 'a', parentId: null },
  { id: 'b', parentId: 'a' },
  { id: 'c', parentId: 'b' },
  { id: 'd', parentId: 'c' },
  { id: 'e', parentId: null },
  { id: 'f', parentId: null },
  { id: 'g', parentId: 'f' },
])

describe('ancestors', () => {
  it('lists parents first up to the root', () => {
    expect(ancestors('d', tree)).toEqual(['c', 'b', 'a'])
    expect(ancestors('a', tree)).toEqual([])
  })

  it('stops on corrupted cyclic data', () => {
    const cyclic = parentMap([{ id: 'x', parentId: 'y' }, { id: 'y', parentId: 'x' }])
    expect(ancestors('x', cyclic)).toEqual(['y'])
  })
})

describe('subtreeHeight', () => {
  it('measures the subtree', () => {
    expect(subtreeHeight('a', tree)).toBe(4)
    expect(subtreeHeight('d', tree)).toBe(1)
    expect(subtreeHeight('f', tree)).toBe(2)
  })
})

describe('checkPlacement', () => {
  it('allows the root and a 5th level', () => {
    expect(checkPlacement('e', null, tree).ok).toBe(true)
    expect(checkPlacement(null, 'd', tree).ok).toBe(true) // nueva etiqueta en el nivel 5
  })

  it('rejects a 6th level', () => {
    expect(checkPlacement('e', 'd', tree).ok).toBe(true) // e pasa al nivel 5
    const deeper = new Map(tree).set('e', 'd')
    expect(checkPlacement(null, 'e', deeper)).toMatchObject({ ok: false, message: expect.stringMatching(/5 levels/) })
  })

  it('takes the subtree height into account', () => {
    // f (altura 2) bajo c (profundidad 3) dejaría a g en el nivel 5: válido.
    expect(checkPlacement('f', 'c', tree).ok).toBe(true)
    // f bajo d dejaría a g en el nivel 6.
    expect(checkPlacement('f', 'd', tree).ok).toBe(false)
  })

  it('rejects cycles and self-parenting', () => {
    expect(checkPlacement('a', 'c', tree)).toMatchObject({ ok: false, message: 'would create a cycle' })
    expect(checkPlacement('a', 'a', tree)).toMatchObject({ ok: false, message: 'a tag cannot be its own parent' })
  })

  it('validParents excludes descendants and too-deep parents', () => {
    expect(validParents('b', tree).sort()).toEqual(['a', 'e', 'f', 'g'])
  })
})

describe('withAncestors', () => {
  it('expands selections with their ancestors without duplicates', () => {
    expect(withAncestors(['c', 'g', 'b'], tree).sort()).toEqual(['a', 'b', 'c', 'f', 'g'])
  })
})

describe('validateTagColor', () => {
  it.each(['', '#1B365D', '#abc'])('accepts %j', c => expect(validateTagColor(c).ok).toBe(true))
  it.each(['red', '#12345', '1B365D', '#GGGGGG'])('rejects %j', c => expect(validateTagColor(c).ok).toBe(false))
})

describe('splitTagInput', () => {
  it('keeps the text after the last separator in the field', () => {
    expect(splitTagInput('Cocina, Regalo; Garan')).toEqual({ names: ['Cocina', 'Regalo'], rest: ' Garan' })
  })

  it('treats commas and semicolons alike and ends with an empty rest', () => {
    expect(splitTagInput('a;b,c,')).toEqual({ names: ['a', 'b', 'c'], rest: '' })
  })

  it('without separators nothing is complete yet', () => {
    expect(splitTagInput('Cocina')).toEqual({ names: [], rest: 'Cocina' })
  })

  it('drops empty parts and repeats ignoring case and accents', () => {
    expect(splitTagInput(' , Electrónica ,, electronica;  Mi   casa ,').names).toEqual(['Electrónica', 'Mi casa'])
  })
})

describe('findTagByName', () => {
  const tags = [{ id: '1', name: 'Electrónica' }, { id: '2', name: 'Cocina' }]

  it('matches ignoring case and accents', () => {
    expect(findTagByName(tags, ' ELECTRONICA ')?.id).toBe('1')
  })

  it('does not match partial names', () => {
    expect(findTagByName(tags, 'Coci')).toBeUndefined()
  })
})
