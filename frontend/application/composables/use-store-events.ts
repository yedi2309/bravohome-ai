import { usePorts } from '../container'
import { useEntityTypeStore } from '../stores/entity-type-store'
import { useLocationStore } from '../stores/location-store'
import { useTagStore } from '../stores/tag-store'

/**
 * Mantiene los tres stores al día con los eventos del hub WebSocket: solo se
 * recargan los que ya se habían cargado (las vistas que no los usan no pagan
 * la petición). Devuelve la función de baja.
 */
export function bindStoresToServerEvents(): () => void {
  const { events } = usePorts()
  const tags = useTagStore()
  const locations = useLocationStore()
  const types = useEntityTypeStore()
  const ignore = () => undefined
  const refreshIfLoaded = (store: { loaded: boolean, refresh: () => Promise<unknown> }) => () => {
    if (store.loaded) void store.refresh().catch(ignore)
  }
  const offs = [
    events.on('tag.mutation', refreshIfLoaded(tags)),
    events.on('location.mutation', refreshIfLoaded(locations)),
    events.on('entity.mutation', refreshIfLoaded(locations)),
    events.on('group.mutation', refreshIfLoaded(types)),
  ]
  return () => offs.forEach(off => off())
}

/** Vacía los stores al cambiar de colección o cerrar sesión. */
export function resetCollectionStores(): void {
  useTagStore().reset()
  useLocationStore().reset()
  useEntityTypeStore().reset()
}
