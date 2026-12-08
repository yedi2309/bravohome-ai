import { defineStore } from 'pinia'
import { computed, shallowRef } from 'vue'
import type { Tag } from '../../domain/models'
import { ancestors, parentMap, withAncestors as expandWithAncestors } from '../../domain/tags'
import { dedupe } from '../../shared/dedupe'
import { usePorts } from '../container'

/** Etiquetas de la colección activa (`useTagStore`, sección 5.3). */
export const useTagStore = defineStore('tags', () => {
  const allTags = shallowRef<readonly Tag[]>([])
  const loaded = shallowRef(false)

  const byId = computed(() => new Map(allTags.value.map(t => [t.id, t])))
  const parents = computed(() => parentMap(allTags.value))

  const refresh = dedupe(async () => {
    allTags.value = await usePorts().taxonomy.listTags()
    loaded.value = true
    return allTags.value
  })

  /** Carga una sola vez; las llamadas concurrentes comparten la petición. */
  async function ensure(): Promise<readonly Tag[]> {
    return loaded.value ? allTags.value : refresh()
  }

  /** Ancestros de una etiqueta, padre primero. */
  function getAncestors(id: string): Tag[] {
    return ancestors(id, parents.value).flatMap(a => byId.value.get(a) ?? [])
  }

  /** Ids indicados más los de todos sus ancestros. */
  function withAncestors(ids: Iterable<string>): string[] {
    return expandWithAncestors(ids, parents.value)
  }

  function reset() {
    allTags.value = []
    loaded.value = false
  }

  return { allTags, loaded, byId, parents, ensure, refresh, getAncestors, withAncestors, reset }
})
