import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it } from 'vitest'
import { pickCollection, type Collection } from '../../domain/models'
import { providePorts, resetPorts } from '../container'
import { useTagStore } from '../stores/tag-store'
import { fakePorts } from '../testing/fakes'
import { resetCollections, useCollections } from './use-collections'
import { createPreferencesSync, provideViewPreferencesSync } from './use-view-preferences-sync'

const col = (id: string, role = 'owner'): Collection => ({ id, name: id, currency: 'EUR', role })
const A = '11111111-1111-4111-8111-111111111111'
const B = '22222222-2222-4222-8222-222222222222'

let ports: ReturnType<typeof fakePorts>

beforeEach(() => {
  setActivePinia(createPinia())
  resetPorts()
  resetCollections()
  ports = fakePorts()
  providePorts(ports)
  provideViewPreferencesSync(createPreferencesSync({ settings: ports.settings, storage: ports.storage, events: ports.events }))
})

describe('pickCollection', () => {
  it('keeps a valid choice, then the default, then the first, else null', () => {
    const list = [col(A), col(B)]
    expect(pickCollection(B, A, list)).toBe(B)
    expect(pickCollection('gone', B, list)).toBe(B)
    expect(pickCollection(null, 'gone', list)).toBe(A)
    expect(pickCollection(A, null, [])).toBeNull()
  })
})

describe('useCollections', () => {
  it('loads once and fixes an invalid active collection', async () => {
    // Arrange
    ports.collections.list_ = [col(A, 'member'), col(B)]
    const c = useCollections()
    // Act
    const id = await Promise.all([c.ensure(B), c.ensure(B)]).then(r => r[0])
    // Assert
    expect(ports.collections.calls).toBe(1)
    expect(id).toBe(B)
    expect(c.active.value?.id).toBe(B)
    expect(c.isOwner.value).toBe(true)
  })

  it('returns null when the user has no collections', async () => {
    expect(await useCollections().ensure()).toBeNull()
  })

  it('switching collection resets the collection stores', async () => {
    ports.collections.list_ = [col(A), col(B)]
    ports.taxonomy.tags = [{ id: 't', parentId: null, name: 't', description: '', color: '', icon: '', entityCount: 0 }]
    const c = useCollections()
    await c.ensure(A)
    const tags = useTagStore()
    await tags.ensure()
    expect(tags.loaded).toBe(true)

    c.select(B)

    expect(tags.loaded).toBe(false)
    expect(c.active.value?.id).toBe(B)
  })
})
