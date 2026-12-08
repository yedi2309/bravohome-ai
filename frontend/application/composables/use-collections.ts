import { computed, shallowRef } from 'vue'
import { pickCollection, type Collection } from '../../domain/models'
import { dedupe } from '../../shared/dedupe'
import { usePorts } from '../container'
import { resetCollectionStores } from './use-store-events'
import { usePreferences } from './use-view-preferences-sync'

/**
 * Colecciones del usuario y colección activa (`use-collections`, sección
 * 5.1). La activa vive en las preferencias (`collectionId`, sincronizada
 * entre dispositivos) y es la que el cliente HTTP envía en `X-Tenant`.
 */
const collections = shallowRef<readonly Collection[]>([])
const loaded = shallowRef(false)

const refresh = dedupe(async () => {
  collections.value = await usePorts().collections.list()
  loaded.value = true
  return collections.value
})

export function useCollections() {
  const prefs = usePreferences()

  const active = computed(() => collections.value.find(c => c.id === prefs.value.collectionId) ?? null)
  const isOwner = computed(() => active.value?.role === 'owner')

  /**
   * Carga las colecciones y fija una activa válida. Devuelve el id activo o
   * `null` si el usuario no tiene ninguna.
   */
  async function ensure(defaultId: string | null = null): Promise<string | null> {
    const list = loaded.value ? collections.value : await refresh()
    const id = pickCollection(prefs.value.collectionId, defaultId, list)
    if (id !== prefs.value.collectionId) prefs.value.collectionId = id
    return id
  }

  /** Cambia de colección: vacía los stores de la anterior. */
  function select(id: string): void {
    if (id === prefs.value.collectionId) return
    resetCollectionStores()
    prefs.value.collectionId = id
  }

  async function reload(defaultId: string | null = null): Promise<string | null> {
    await refresh()
    return ensure(defaultId)
  }

  return { collections, loaded, active, isOwner, ensure, select, reload }
}

/** Olvida las colecciones (cierre de sesión). */
export function resetCollections(): void {
  collections.value = []
  loaded.value = false
}
