/**
 * Deduplica llamadas concurrentes: mientras hay una petición en vuelo, las
 * llamadas siguientes reciben la misma promesa en lugar de lanzar otra.
 */
export function dedupe<T>(fn: () => Promise<T>): () => Promise<T> {
  let inflight: Promise<T> | null = null
  return () => {
    inflight ??= fn().finally(() => {
      inflight = null
    })
    return inflight
  }
}

/**
 * Limita la frecuencia de `fn`: se ejecuta como mucho una vez cada `ms`
 * milisegundos y la última llamada del intervalo no se pierde (trailing).
 */
export function throttle(fn: () => void, ms: number): (() => void) & { cancel(): void } {
  let last = Number.NEGATIVE_INFINITY
  let timer: ReturnType<typeof setTimeout> | null = null
  const run = () => {
    timer = null
    last = Date.now()
    fn()
  }
  const t = () => {
    const wait = last + ms - Date.now()
    if (wait <= 0 && timer === null) run()
    else timer ??= setTimeout(run, Math.max(wait, 0))
  }
  t.cancel = () => {
    if (timer !== null) clearTimeout(timer)
    timer = null
  }
  return t
}
