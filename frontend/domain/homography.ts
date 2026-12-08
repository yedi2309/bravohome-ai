/**
 * Homografía proyectiva de 4 puntos para el escáner AR (sección 5.4.4):
 * proyecta la ficha flotante de una entidad en perspectiva real bajo cada
 * código QR detectado, aplicada con CSS `matrix3d(...)`.
 */
export interface Point {
  readonly x: number
  readonly y: number
}

export type Quad = readonly [Point, Point, Point, Point]

/** Matriz 3x3 por filas [h0..h8] con h8 = 1. */
export type Homography = readonly [number, number, number, number, number, number, number, number, number]

const EPSILON = 1e-10

/**
 * Resuelve A·x = b por eliminación gaussiana con pivoteo parcial. Devuelve
 * `null` si el sistema es singular (puntos colineales o repetidos).
 */
function solveLinear(a: number[][], b: number[]): number[] | null {
  const n = b.length
  const m = a.map((row, i) => [...row, b[i]!])
  for (let col = 0; col < n; col++) {
    let pivot = col
    for (let r = col + 1; r < n; r++) {
      if (Math.abs(m[r]![col]!) > Math.abs(m[pivot]![col]!)) pivot = r
    }
    if (Math.abs(m[pivot]![col]!) < EPSILON) return null
    ;[m[col], m[pivot]] = [m[pivot]!, m[col]!]
    const p = m[col]!
    for (let r = 0; r < n; r++) {
      if (r === col) continue
      const row = m[r]!
      const f = row[col]! / p[col]!
      if (f === 0) continue
      for (let c = col; c <= n; c++) row[c]! -= f * p[c]!
    }
  }
  return m.map((row, i) => row[n]! / row[i]!)
}

/**
 * Homografía H que lleva cada punto de `src` a su correspondiente en `dst`
 * (dst ~ H·src). `null` si los cuadriláteros son degenerados.
 */
export function solveHomography(src: Quad, dst: Quad): Homography | null {
  const a: number[][] = []
  const b: number[] = []
  for (let i = 0; i < 4; i++) {
    const { x, y } = src[i]!
    const { x: u, y: v } = dst[i]!
    a.push([x, y, 1, 0, 0, 0, -x * u, -y * u])
    b.push(u)
    a.push([0, 0, 0, x, y, 1, -x * v, -y * v])
    b.push(v)
  }
  const h = solveLinear(a, b)
  if (h === null || h.some(v => !Number.isFinite(v))) return null
  return [h[0]!, h[1]!, h[2]!, h[3]!, h[4]!, h[5]!, h[6]!, h[7]!, 1]
}

/** Aplica la homografía a un punto. */
export function applyHomography(h: Homography, p: Point): Point {
  const w = h[6] * p.x + h[7] * p.y + h[8]
  return { x: (h[0] * p.x + h[1] * p.y + h[2]) / w, y: (h[3] * p.x + h[4] * p.y + h[5]) / w }
}

/**
 * Los 16 valores de CSS `matrix3d` (orden por columnas) equivalentes a la
 * homografía. El elemento debe usar `transform-origin: 0 0`.
 */
export function homographyToMatrix3d(h: Homography): number[] {
  return [
    h[0], h[3], 0, h[6],
    h[1], h[4], 0, h[7],
    0, 0, 1, 0,
    h[2], h[5], 0, h[8],
  ]
}

/** Cadena CSS lista para `style.transform`. */
export function matrix3dCss(h: Homography): string {
  return `matrix3d(${homographyToMatrix3d(h).map(v => Number(v.toFixed(10))).join(',')})`
}

/** Esquinas de un rectángulo w×h en el orden de las de un QR (horario). */
export function rectQuad(width: number, height: number): Quad {
  return [{ x: 0, y: 0 }, { x: width, y: 0 }, { x: width, y: height }, { x: 0, y: height }]
}

/**
 * Suavizado exponencial (LERP) entre la posición anterior y la detectada;
 * `alpha` = 0.6 en el escáner AR para amortiguar el temblor de la cámara.
 */
export function lerpQuad(prev: Quad, next: Quad, alpha = 0.6): Quad {
  const l = (a: Point, b: Point): Point => ({ x: a.x + (b.x - a.x) * alpha, y: a.y + (b.y - a.y) * alpha })
  return [l(prev[0], next[0]), l(prev[1], next[1]), l(prev[2], next[2]), l(prev[3], next[3])]
}
