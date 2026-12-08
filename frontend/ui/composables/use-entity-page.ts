import { inject, provide, shallowRef, type InjectionKey, type ShallowRef } from 'vue'
import type { EntityResponse, PathItemResponse } from '../../adapters/api/types/data-contracts'
import { useUserApi } from '../../adapters/composables/use-user-api'

/**
 * Estado compartido entre una página de entidad y sus pestañas hijas
 * (`/item/:id`, `/item/:id/edit`, `/item/:id/maintenance`).
 */
export interface EntityPage {
  entity: ShallowRef<EntityResponse | null>
  path: ShallowRef<PathItemResponse[]>
  error: ShallowRef<unknown>
  reload: () => Promise<void>
}

const KEY: InjectionKey<EntityPage> = Symbol('entity-page')

export function provideEntityPage(id: () => string): EntityPage {
  const api = useUserApi()
  const entity = shallowRef<EntityResponse | null>(null)
  const path = shallowRef<PathItemResponse[]>([])
  const error = shallowRef<unknown>(null)
  async function reload() {
    const current = id()
    try {
      const [e, p] = await Promise.all([api.items.get(current), api.items.path(current).catch(() => [])])
      if (current !== id()) return
      entity.value = e
      path.value = p
      error.value = null
    }
    catch (err) {
      error.value = err
    }
  }
  const page = { entity, path, error, reload }
  provide(KEY, page)
  return page
}

export function useEntityPage(): EntityPage {
  const page = inject(KEY)
  if (!page) throw new Error('useEntityPage outside an entity page')
  return page
}
