import { shallowRef, type Ref } from 'vue'
import { SERVER_TOPICS, type ServerEvents, type ServerTopic } from '../../application/ports'
import { throttle } from '../../shared/dedupe'

/**
 * Cliente WebSocket de /api/v1/ws/events (sección 5.3):
 *
 *  - Una sola conexión por pestaña, ligada a la colección activa
 *    (`?tenant=<id>`); cambiar de colección reconecta.
 *  - Subprotocolo ["bh-auth", attachmentToken]. El navegador envía además la
 *    cookie de sesión, que el backend comprueba primero.
 *  - Reconexión con espera exponencial de 1 s a 30 s.
 *  - Cada tema se entrega como mucho una vez por intervalo (throttle), porque
 *    una importación puede emitir cientos de `entity.mutation` seguidos.
 */
export type ConnectionState = 'idle' | 'connecting' | 'open' | 'closed'

export interface ServerEventsOptions {
  /** URL base ws(s)://host; por defecto el origen de la página. */
  baseUrl?: string
  attachmentToken?: () => string | null
  WebSocket?: new (url: string, protocols?: string | string[]) => WebSocket
  minBackoffMs?: number
  maxBackoffMs?: number
  throttleMs?: number
}

export interface ServerEventsClient extends ServerEvents {
  readonly state: Ref<ConnectionState>
  /** Conecta a la colección (o reconecta si cambió); `null` desconecta. */
  connect(tenant: string | null): void
  disconnect(): void
}

const TOPICS = new Set<string>(SERVER_TOPICS)

function defaultBaseUrl(): string {
  const loc = globalThis.location
  if (!loc) return 'ws://localhost'
  return `${loc.protocol === 'https:' ? 'wss' : 'ws'}://${loc.host}`
}

export function createServerEvents(o: ServerEventsOptions = {}): ServerEventsClient {
  const minBackoff = o.minBackoffMs ?? 1000
  const maxBackoff = o.maxBackoffMs ?? 30_000
  const throttleMs = o.throttleMs ?? 750
  const WS = o.WebSocket ?? globalThis.WebSocket
  const state = shallowRef<ConnectionState>('idle')
  const handlers = new Map<ServerTopic, Set<() => void>>()
  const throttled = new Map<ServerTopic, ReturnType<typeof throttle>>()
  let socket: WebSocket | null = null
  let tenant: string | null = null
  let backoff = minBackoff
  let retryTimer: ReturnType<typeof setTimeout> | null = null

  function dispatch(topic: ServerTopic) {
    let t = throttled.get(topic)
    if (!t) {
      t = throttle(() => {
        for (const h of handlers.get(topic) ?? []) {
          try {
            h()
          }
          catch { /* un suscriptor no debe cortar a los demás */ }
        }
      }, throttleMs)
      throttled.set(topic, t)
    }
    t()
  }

  function open() {
    if (tenant === null || !WS) return
    const url = `${o.baseUrl ?? defaultBaseUrl()}/api/v1/ws/events?tenant=${encodeURIComponent(tenant)}`
    const token = o.attachmentToken?.()
    state.value = 'connecting'
    const ws = token ? new WS(url, ['bh-auth', token]) : new WS(url)
    socket = ws
    ws.onopen = () => {
      if (socket !== ws) return
      backoff = minBackoff
      state.value = 'open'
    }
    ws.onmessage = (ev: MessageEvent) => {
      if (socket !== ws || typeof ev.data !== 'string') return
      let topic: unknown
      try {
        topic = (JSON.parse(ev.data) as { event?: unknown }).event
      }
      catch {
        return
      }
      if (typeof topic === 'string' && TOPICS.has(topic)) dispatch(topic as ServerTopic)
    }
    ws.onclose = () => {
      if (socket !== ws) return
      socket = null
      state.value = 'closed'
      scheduleReconnect()
    }
    ws.onerror = () => {
      // onclose llega a continuación y programa la reconexión.
    }
  }

  function scheduleReconnect() {
    if (tenant === null || retryTimer !== null) return
    const wait = backoff
    backoff = Math.min(backoff * 2, maxBackoff)
    retryTimer = setTimeout(() => {
      retryTimer = null
      open()
    }, wait)
  }

  function closeSocket() {
    if (retryTimer !== null) clearTimeout(retryTimer)
    retryTimer = null
    const ws = socket
    socket = null
    if (ws) {
      ws.onopen = ws.onmessage = ws.onclose = ws.onerror = null
      ws.close(1000)
    }
  }

  return {
    state,
    connect(next) {
      if (next === tenant && (socket !== null || retryTimer !== null)) return
      closeSocket()
      tenant = next
      backoff = minBackoff
      if (next === null) {
        state.value = 'idle'
        return
      }
      open()
    },
    disconnect() {
      tenant = null
      closeSocket()
      for (const t of throttled.values()) t.cancel()
      state.value = 'idle'
    },
    on(topic, handler) {
      let set = handlers.get(topic)
      if (!set) {
        set = new Set()
        handlers.set(topic, set)
      }
      set.add(handler)
      return () => set.delete(handler)
    },
  }
}

// --- Instancia única de la SPA ----------------------------------------------

let instance: ServerEventsClient | null = null

export function provideServerEvents(client: ServerEventsClient): void {
  instance = client
}

/** Conexión WebSocket única de la pestaña. */
export function useServerEvents(): ServerEventsClient {
  if (instance === null) throw new Error('server events not provided: missing composition root plugin')
  return instance
}
