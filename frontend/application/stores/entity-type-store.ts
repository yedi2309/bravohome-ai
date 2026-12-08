import { defineStore } from 'pinia'
import { computed, shallowRef } from 'vue'
import type { EntityType } from '../../domain/models'
import { dedupe } from '../../shared/dedupe'
import { usePorts } from '../container'

/** Tipos de entidad de la colección (`useEntityTypeStore`, sección 5.3). */
export const useEntityTypeStore = defineStore('entityTypes', () => {
  const allTypes = shallowRef<readonly EntityType[]>([])
  const loaded = shallowRef(false)

  const locationTypes = computed(() => allTypes.value.filter(t => t.isLocation))
  const itemTypes = computed(() => allTypes.value.filter(t => !t.isLocation))
  const byId = computed(() => new Map(allTypes.value.map(t => [t.id, t])))

  const refresh = dedupe(async () => {
    allTypes.value = await usePorts().taxonomy.listEntityTypes()
    loaded.value = true
    return allTypes.value
  })

  async function ensure(): Promise<readonly EntityType[]> {
    return loaded.value ? allTypes.value : refresh()
  }

  function reset() {
    allTypes.value = []
    loaded.value = false
  }

  return { allTypes, loaded, locationTypes, itemTypes, byId, ensure, refresh, reset }
})
