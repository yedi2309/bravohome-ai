import type { Ports } from './ports'

/**
 * Registro de puertos (inyección de dependencias mínima). El composition root
 * llama a `providePorts` una vez al arrancar; los tests, con dobles.
 */
let current: Ports | null = null

export function providePorts(ports: Ports): void {
  current = ports
}

export function usePorts(): Ports {
  if (current === null) throw new Error('ports not provided: missing composition root plugin')
  return current
}

/** Solo para tests. */
export function resetPorts(): void {
  current = null
}
