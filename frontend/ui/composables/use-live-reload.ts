import { onBeforeUnmount, onMounted } from 'vue'
import type { ServerTopic } from '../../application/ports'
import { useServerEvents } from '../../adapters/composables/use-server-events'

/**
 * Recarga los datos de una vista al montarla y cuando llega un evento
 * WebSocket de los temas indicados (con un pequeño debounce para agrupar
 * ráfagas de mutaciones, p. ej. acciones masivas).
 */
export function useLiveReload(topics: readonly ServerTopic[], load: () => unknown, delay = 400): () => void {
  let timer: ReturnType<typeof setTimeout> | null = null
  const schedule = () => {
    if (timer) clearTimeout(timer)
    timer = setTimeout(() => void load(), delay)
  }
  let offs: (() => void)[] = []
  onMounted(() => {
    void load()
    const events = useServerEvents()
    offs = topics.map(topic => events.on(topic, schedule))
  })
  onBeforeUnmount(() => {
    offs.forEach(off => off())
    if (timer) clearTimeout(timer)
  })
  return schedule
}
