import { describe, expect, it } from 'vitest'
import { flattenLocations, type TreeNode } from './models'

const node = (id: string, isLocation: boolean, children: TreeNode[] = []): TreeNode =>
  ({ id, name: id.toUpperCase(), icon: '', isLocation, children })

describe('flattenLocations', () => {
  it('lists locations in pre-order with their path, skipping items but not their children', () => {
    const tree = [
      node('house', true, [
        node('kitchen', true, [node('drill', false)]),
        node('toolbox', false, [node('drawer', true)]),
      ]),
      node('garage', true),
    ]

    const out = flattenLocations(tree)

    expect(out.map(l => [l.id, l.depth, l.path.join('/')])).toEqual([
      ['house', 0, 'HOUSE'],
      ['kitchen', 1, 'HOUSE/KITCHEN'],
      ['drawer', 1, 'HOUSE/TOOLBOX/DRAWER'],
      ['garage', 0, 'GARAGE'],
    ])
  })
})
