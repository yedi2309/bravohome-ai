import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it } from 'vitest'
import type { Tag } from '../../domain/models'
import { bindStoresToServerEvents, resetCollectionStores } from '../composables/use-store-events'
import { providePorts, resetPorts } from '../container'
import { fakePorts } from '../testing/fakes'
import { useEntityTypeStore } from './entity-type-store'
import { useLocationStore } from './location-store'
import { useTagStore } from './tag-store'

const tag = (id: string, parentId: string | null = null): Tag =>
  ({ id, parentId, name: id, description: '', color: '', icon: '', entityCount: 0 })

let ports: ReturnType<typeof fakePorts>

beforeEach(() => {
  setActivePinia(createPinia())
  resetPorts()
  ports = fakePorts()
  providePorts(ports)
})

describe('useTagStore', () => {
  it('deduplicates concurrent loads and caches the result', async () => {
    ports.taxonomy.tags = [tag('a'), tag('b', 'a')]
    const store = useTagStore()

    await Promise.all([store.ensure(), store.ensure(), store.ensure()])
    await store.ensure()

    expect(ports.taxonomy.calls.tags).toBe(1)
    expect(store.allTags).toHaveLength(2)
  })

  it('resolves ancestors and expands selections', async () => {
    ports.taxonomy.tags = [tag('a'), tag('b', 'a'), tag('c', 'b')]
    const store = useTagStore()
    await store.ensure()

    expect(store.getAncestors('c').map(t => t.id)).toEqual(['b', 'a'])
    expect(store.withAncestors(['c']).sort()).toEqual(['a', 'b', 'c'])
  })
})

describe('useEntityTypeStore', () => {
  it('splits location and item types', async () => {
    ports.taxonomy.types = [
      { id: 'l', name: 'Room', description: '', icon: '', isLocation: true, defaultTemplateId: null },
      { id: 'i', name: 'Item', description: '', icon: '', isLocation: false, defaultTemplateId: null },
    ]
    const store = useEntityTypeStore()
    await store.ensure()

    expect(store.locationTypes.map(t => t.id)).toEqual(['l'])
    expect(store.itemTypes.map(t => t.id)).toEqual(['i'])
  })
})

describe('useLocationStore', () => {
  it('exposes root locations and the flattened list', async () => {
    ports.taxonomy.tree = [
      { id: 'house', name: 'House', icon: '', isLocation: true, children: [
        { id: 'kitchen', name: 'Kitchen', icon: '', isLocation: true, children: [] },
      ] },
      { id: 'loose', name: 'Loose item', icon: '', isLocation: false, children: [] },
    ]
    const store = useLocationStore()
    await store.ensure()

    expect(store.parents.map(n => n.id)).toEqual(['house'])
    expect(store.Locations.map(l => l.path.join(' / '))).toEqual(['House', 'House / Kitchen'])
    expect(store.byId.get('kitchen')?.depth).toBe(1)
  })
})

describe('bindStoresToServerEvents', () => {
  it('refreshes only stores that were loaded', async () => {
    const tags = useTagStore()
    await tags.ensure()
    const off = bindStoresToServerEvents()

    ports.events.emit('tag.mutation')
    ports.events.emit('location.mutation')
    await Promise.resolve()

    expect(ports.taxonomy.calls.tags).toBe(2)
    expect(ports.taxonomy.calls.tree).toBe(0)
    off()
    expect(ports.events.count('tag.mutation')).toBe(0)
  })

  it('resetCollectionStores forces a reload on next use', async () => {
    const tags = useTagStore()
    await tags.ensure()
    resetCollectionStores()
    expect(tags.loaded).toBe(false)
    await tags.ensure()
    expect(ports.taxonomy.calls.tags).toBe(2)
  })
})
