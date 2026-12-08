/**
 * Acciones masivas de la tabla de entidades (sección 5.4.2). Son cálculos
 * puros: la UI ejecuta después los PATCH de uno en uno (secuencialmente, para
 * no provocar bloqueos de escritura en SQLite).
 */
export interface Tagged {
  readonly id: string
  readonly tagIds: readonly string[]
}

/** Etiquetas que tienen todas las entidades seleccionadas. */
export function commonTags(items: readonly Tagged[]): string[] {
  if (items.length === 0) return []
  const [head, ...rest] = items
  return head!.tagIds.filter(t => rest.every(i => i.tagIds.includes(t)))
}

/** Etiquetas que tiene al menos una de las entidades seleccionadas. */
export function anyTags(items: readonly Tagged[]): string[] {
  return [...new Set(items.flatMap(i => [...i.tagIds]))]
}

export interface TagChange {
  readonly id: string
  readonly tagIds: string[]
}

/**
 * Cambios de etiquetas por entidad: añade `add` y quita `remove`. Solo
 * devuelve las entidades cuyo conjunto cambia (menos peticiones).
 */
export function planTagChanges(items: readonly Tagged[], add: readonly string[], remove: readonly string[]): TagChange[] {
  const rm = new Set(remove)
  const out: TagChange[] = []
  for (const item of items) {
    const next = [...new Set([...item.tagIds.filter(t => !rm.has(t)), ...add.filter(t => !rm.has(t))])]
    const same = next.length === item.tagIds.length && next.every(t => item.tagIds.includes(t))
    if (!same) out.push({ id: item.id, tagIds: next })
  }
  return out
}

export interface BulkProgress {
  done: number
  failed: string[]
  total: number
}

/**
 * Ejecuta `task` para cada elemento en serie (nunca en paralelo). Un fallo
 * no detiene el resto: se informa en `failed`.
 */
export async function runSequentially<T>(
  items: readonly T[],
  key: (item: T) => string,
  task: (item: T) => Promise<unknown>,
  onProgress?: (p: BulkProgress) => void,
): Promise<BulkProgress> {
  const p: BulkProgress = { done: 0, failed: [], total: items.length }
  for (const item of items) {
    try {
      await task(item)
    }
    catch {
      p.failed.push(key(item))
    }
    p.done++
    onProgress?.({ ...p, failed: [...p.failed] })
  }
  return p
}
