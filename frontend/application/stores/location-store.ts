import { defineStore } from 'pinia'
import { computed, shallowRef } from 'vue'
import { flattenLocations, type TreeNode } from '../../domain/models'
import { dedupe } from '../../shared/dedupe'
import { usePorts } from '../container'

/**
 * Ubicaciones de la colección (`useLocationStore`, sección 5.3): el árbol sin
 * artículos, las ubicaciones raíz (`parents`) y la lista aplanada con rutas
 * (`Locations`) para selectores y breadcrumbs.
 */
export const useLocationStore = defineStore('locations', () => {
  const tree = shallowRef<readonly TreeNode[]>([])
  const loaded = shallowRef(false)

  /** Ubicaciones raíz (grid de /home). */
  const parents = computed(() => tree.value.filter(n => n.isLocation))
  const Locations = computed(() => flattenLocations(tree.value))
  const byId = computed(() => new Map(Locations.value.map(l => [l.id, l])))

  const refresh = dedupe(async () => {
    tree.value = await usePorts().taxonomy.entityTree(false)
    loaded.value = true
    return tree.value
  })

  async function ensure(): Promise<readonly TreeNode[]> {
    return loaded.value ? tree.value : refresh()
  }

  function reset() {
    tree.value = []
    loaded.value = false
  }

  return { tree, loaded, parents, Locations, byId, ensure, refresh, reset }
})
