import type { KeyValueStorage } from '../../application/ports'

/**
 * KeyValueStorage sobre localStorage. Tolera navegadores con el
 * almacenamiento bloqueado (modo privado, cuota llena): la app sigue
 * funcionando con las preferencias en memoria.
 */
export function createLocalStorage(storage: Storage | undefined = globalThis.localStorage, target: EventTarget | undefined = globalThis.window): KeyValueStorage {
  return {
    get(key) {
      try {
        return storage?.getItem(key) ?? null
      }
      catch {
        return null
      }
    },
    set(key, value) {
      try {
        storage?.setItem(key, value)
      }
      catch { /* cuota llena o almacenamiento bloqueado */ }
    },
    remove(key) {
      try {
        storage?.removeItem(key)
      }
      catch { /* almacenamiento bloqueado */ }
    },
    watch(key, onChange) {
      if (!target) return () => undefined
      const listener = (e: Event) => {
        const se = e as StorageEvent
        if (se.key === key) onChange(se.newValue)
      }
      target.addEventListener('storage', listener)
      return () => target.removeEventListener('storage', listener)
    },
  }
}

/** Memoria (tests y entornos sin localStorage). */
export function createMemoryStorage(initial: Record<string, string> = {}): KeyValueStorage {
  const data = new Map(Object.entries(initial))
  return {
    get: key => data.get(key) ?? null,
    set: (key, value) => void data.set(key, value),
    remove: key => void data.delete(key),
  }
}
