import { lerpQuad, matrix3dCss, rectQuad, solveHomography, type Quad } from './homography'

/**
 * Seguimiento de códigos QR del escáner AR (sección 5.4.4, estados 2):
 * suaviza las esquinas con LERP 0.6, mantiene como máximo 10 tarjetas y
 * expulsa las que llevan más de 1,5 s sin detectarse. No conoce el DOM: la
 * página pinta `transform` en cada tarjeta.
 */
export const AR_LERP = 0.6
export const AR_MAX_CARDS = 10
export const AR_STALE_MS = 1500
export const AR_FRAME_MS = 50
export const AR_ENTITY_TTL_MS = 60_000

export interface Detection {
  /** Texto del QR. */
  readonly value: string
  /** Esquinas en píxeles de pantalla: sup-izq, sup-der, inf-der, inf-izq. */
  readonly corners: Quad
}

export interface TrackedCard {
  readonly value: string
  corners: Quad
  lastSeen: number
  /** CSS `matrix3d(...)` que lleva la tarjeta (w×h) a las esquinas. */
  transform: string | null
}

export class ArTracker {
  private readonly cards = new Map<string, TrackedCard>()

  constructor(
    private readonly cardWidth: number,
    private readonly cardHeight: number,
    private readonly opts = { lerp: AR_LERP, max: AR_MAX_CARDS, staleMs: AR_STALE_MS },
  ) {}

  /** Aplica las detecciones de un fotograma y devuelve las tarjetas vivas. */
  update(detections: readonly Detection[], now: number): TrackedCard[] {
    for (const d of detections) {
      const card = this.cards.get(d.value)
      if (card) {
        card.corners = lerpQuad(card.corners, d.corners, this.opts.lerp)
        card.lastSeen = now
        card.transform = this.transformFor(card.corners)
      }
      else if (this.cards.size < this.opts.max) {
        this.cards.set(d.value, { value: d.value, corners: d.corners, lastSeen: now, transform: this.transformFor(d.corners) })
      }
    }
    for (const [k, c] of this.cards) {
      if (now - c.lastSeen > this.opts.staleMs) this.cards.delete(k)
    }
    return [...this.cards.values()]
  }

  get size(): number {
    return this.cards.size
  }

  clear(): void {
    this.cards.clear()
  }

  /**
   * La tarjeta se coloca justo debajo del QR: se proyecta el rectángulo de
   * la tarjeta sobre un cuadrilátero desplazado una altura de QR hacia abajo.
   */
  private transformFor(q: Quad): string | null {
    const [tl, tr, br, bl] = q
    const down = { x: bl.x - tl.x, y: bl.y - tl.y }
    const dst: Quad = [
      { x: bl.x + down.x * 0.15, y: bl.y + down.y * 0.15 },
      { x: br.x + down.x * 0.15, y: br.y + down.y * 0.15 },
      { x: br.x + down.x * 1.15, y: br.y + down.y * 1.15 },
      { x: bl.x + down.x * 1.15, y: bl.y + down.y * 1.15 },
    ]
    void tr
    const h = solveHomography(rectQuad(this.cardWidth, this.cardHeight), dst)
    return h ? matrix3dCss(h) : null
  }
}

/** Caché con caducidad (entidades resueltas, 60 s). */
export class TtlCache<V> {
  private readonly map = new Map<string, { value: V, at: number }>()
  constructor(private readonly ttl = AR_ENTITY_TTL_MS) {}

  get(key: string, now: number): V | undefined {
    const e = this.map.get(key)
    if (!e) return undefined
    if (now - e.at > this.ttl) {
      this.map.delete(key)
      return undefined
    }
    return e.value
  }

  set(key: string, value: V, now: number): void {
    this.map.set(key, { value, at: now })
  }
}
