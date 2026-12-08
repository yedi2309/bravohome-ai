import { ref, watch, type Ref, type WatchStopHandle } from 'vue'
import {
  DEVICE_LOCAL_KEYS, PREFERENCES_STORAGE_KEY, sanitizePreferences, threeWayMerge, toSynced,
  type SyncedPreferences, type ViewPreferences,
} from '../../domain/preferences'
import { isPlainObject, jsonClone, jsonEqual } from '../../shared/equal'
import type { KeyValueStorage, ServerEvents, SettingsGateway } from '../ports'

/** Clave con la última versión sincronizada (la base de la fusión). */
export const PREFERENCES_BASE_KEY = `${PREFERENCES_STORAGE_KEY}:base`

export interface PreferencesSyncOptions {
  settings: SettingsGateway
  storage: KeyValueStorage
  events: ServerEvents
  debounceMs?: number
  retryMs?: number
  onConflict?: (fields: string[]) => void
}

export interface PreferencesSync {
  readonly prefs: Ref<ViewPreferences>
  /** Primera lectura del servidor y suscripción a `user.mutation`. */
  start(): Promise<void>
  stop(): void
  /** Lee el servidor y fusiona (también se llama tras `user.mutation`). */
  pull(): Promise<void>
  /** Envía ya los cambios pendientes sin esperar al debounce. */
  flush(): Promise<void>
  /** Hay cambios locales pendientes de subir. */
  readonly dirty: Ref<boolean>
}

/**
 * Sincronización bidireccional de preferencias (sección 5.3):
 *
 *  - Cada cambio se guarda al instante en localStorage y se sube a
 *    /v1/users/self/settings con un debounce de 400 ms.
 *  - Control de revisión: cada subida incrementa un contador; una lectura que
 *    se solapa con una subida se descarta y se repite, para no deshacer el
 *    cambio propio con una respuesta antigua.
 *  - Fusión a tres bandas campo a campo contra la última versión sincronizada
 *    (guardada también en localStorage, así sobrevive a recargas).
 *  - Si la subida falla, se reintenta cada segundo.
 *  - El evento WS `user.mutation` (otro dispositivo guardó) dispara una
 *    lectura. `itemDisplayView` y `shownMultiTabWarning` no se sincronizan.
 */
export function createPreferencesSync(o: PreferencesSyncOptions): PreferencesSync {
  const debounceMs = o.debounceMs ?? 400
  const retryMs = o.retryMs ?? 1000
  const prefs = ref<ViewPreferences>(readLocal(o.storage)) as Ref<ViewPreferences>
  const dirty = ref(false)
  let base: SyncedPreferences | null = readBase(o.storage)
  let pushTimer: ReturnType<typeof setTimeout> | null = null
  let pushing: Promise<void> | null = null
  let revision = 0
  let started = false
  let stopWatch: WatchStopHandle | null = null
  const unsubscribe: (() => void)[] = []

  const persistLocal = () => o.storage.set(PREFERENCES_STORAGE_KEY, JSON.stringify(prefs.value))
  const persistBase = () => {
    if (base === null) o.storage.remove(PREFERENCES_BASE_KEY)
    else o.storage.set(PREFERENCES_BASE_KEY, JSON.stringify(base))
  }

  /** Sustituye las preferencias sin que el watcher programe una subida. */
  function apply(next: ViewPreferences) {
    if (!jsonEqual(next, prefs.value)) prefs.value = next
    persistLocal()
  }

  function schedulePush(delay = debounceMs) {
    if (!started) return
    if (pushTimer !== null) clearTimeout(pushTimer)
    pushTimer = setTimeout(() => {
      pushTimer = null
      void push()
    }, delay)
  }

  async function push(): Promise<void> {
    if (pushing) {
      await pushing
      if (!dirty.value) return
    }
    const snapshot = toSynced(prefs.value)
    if (base !== null && jsonEqual(snapshot, base)) {
      dirty.value = false
      return
    }
    const rev = ++revision
    pushing = (async () => {
      try {
        await o.settings.save(snapshot as unknown as Record<string, unknown>)
        base = snapshot
        persistBase()
        if (rev === revision && jsonEqual(toSynced(prefs.value), snapshot)) dirty.value = false
      }
      catch {
        schedulePush(retryMs)
      }
      finally {
        pushing = null
      }
    })()
    await pushing
  }

  async function pull(): Promise<void> {
    for (let attempt = 0; attempt < 3; attempt++) {
      if (pushing) await pushing
      const rev = revision
      const raw = await o.settings.load()
      // Una subida empezó o terminó durante la lectura: la respuesta puede ser
      // anterior a nuestro propio cambio. Se vuelve a leer.
      if (rev !== revision || pushing) continue
      reconcile(raw)
      return
    }
  }

  function reconcile(raw: unknown) {
    const local = prefs.value
    const localSynced = toSynced(local)
    // Servidor sin preferencias (usuario nuevo): se suben las locales.
    if (!isPlainObject(raw) || Object.keys(raw).length === 0) {
      dirty.value = true
      schedulePush(0)
      return
    }
    const remote = toSynced(sanitizePreferences({ ...raw, ...pickDeviceLocal(local) }))
    // Sin base (primer dispositivo o almacenamiento borrado) gana el servidor.
    const { merged, conflicts, localAhead } = threeWayMerge(base ?? localSynced, localSynced, remote)
    base = remote
    persistBase()
    apply(sanitizePreferences({ ...merged, ...pickDeviceLocal(local) }))
    if (conflicts.length > 0) o.onConflict?.(conflicts)
    dirty.value = localAhead
    if (localAhead) schedulePush(0)
  }

  async function start() {
    if (started) return
    started = true
    stopWatch = watch(prefs, () => {
      persistLocal()
      if (base === null || !jsonEqual(toSynced(prefs.value), base)) {
        dirty.value = true
        schedulePush()
      }
    }, { deep: true, flush: 'sync' })
    unsubscribe.push(o.events.on('user.mutation', () => {
      void pull().catch(() => undefined)
    }))
    if (o.storage.watch) {
      // Otra pestaña guardó: se adopta su estado (ella se encarga de subirlo).
      unsubscribe.push(o.storage.watch(PREFERENCES_STORAGE_KEY, (value) => {
        if (value === null) return
        try {
          const next = sanitizePreferences(JSON.parse(value))
          base = readBase(o.storage)
          if (!jsonEqual(next, prefs.value)) prefs.value = next
        }
        catch { /* valor corrupto: se ignora */ }
      }))
    }
    await pull()
  }

  function stop() {
    started = false
    stopWatch?.()
    stopWatch = null
    for (const u of unsubscribe.splice(0)) u()
    if (pushTimer !== null) clearTimeout(pushTimer)
    pushTimer = null
  }

  async function flush() {
    if (pushTimer !== null) {
      clearTimeout(pushTimer)
      pushTimer = null
    }
    if (dirty.value) await push()
    else if (pushing) await pushing
  }

  return { prefs, dirty, start, stop, pull, flush }
}

function pickDeviceLocal(p: ViewPreferences): Partial<ViewPreferences> {
  const out: Record<string, unknown> = {}
  for (const k of DEVICE_LOCAL_KEYS) out[k] = jsonClone(p[k])
  return out as Partial<ViewPreferences>
}

function readLocal(storage: KeyValueStorage): ViewPreferences {
  try {
    const raw = storage.get(PREFERENCES_STORAGE_KEY)
    return sanitizePreferences(raw === null ? null : JSON.parse(raw))
  }
  catch {
    return sanitizePreferences(null)
  }
}

function readBase(storage: KeyValueStorage): SyncedPreferences | null {
  try {
    const raw = storage.get(PREFERENCES_BASE_KEY)
    return raw === null ? null : toSynced(sanitizePreferences(JSON.parse(raw)))
  }
  catch {
    return null
  }
}

// --- Instancia única de la SPA ----------------------------------------------

let instance: PreferencesSync | null = null

/** Registra la instancia única (composition root). */
export function provideViewPreferencesSync(sync: PreferencesSync): void {
  instance = sync
}

/** Sincronización de preferencias de la SPA (singleton). */
export function useViewPreferencesSync(): PreferencesSync {
  if (instance === null) throw new Error('preferences sync not provided: missing composition root plugin')
  return instance
}

/** Atajo: las preferencias reactivas. */
export function usePreferences(): Ref<ViewPreferences> {
  return useViewPreferencesSync().prefs
}
