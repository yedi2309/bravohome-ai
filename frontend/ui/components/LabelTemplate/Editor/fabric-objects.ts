import { classRegistry, Rect, type TClassProperties } from 'fabric'

/**
 * Objeto "barcode" del editor: un rectángulo que dibuja un patrón de barras
 * (o de módulos QR) con el formato y el contenido. El render real lo hace
 * el backend (`labelmaker`, tipo "barcode" con `format` y `data`); aquí solo
 * se muestra su caja para colocarlo.
 */
export class BarcodeObject extends Rect {
  static override type = 'barcode'
  format = 'qr'
  data = '{{asset_url}}'

  static override ownDefaults = { ...Rect.ownDefaults, fill: '#ffffff', stroke: '#111111', strokeWidth: 0 }

  constructor(options: Partial<TClassProperties<BarcodeObject>> & { format?: string, data?: string } = {}) {
    super(options)
    if (options.format) this.format = options.format
    if (options.data !== undefined) this.data = options.data
  }

  override _render(ctx: CanvasRenderingContext2D) {
    const w = this.width
    const h = this.height
    ctx.save()
    ctx.fillStyle = '#ffffff'
    ctx.fillRect(-w / 2, -h / 2, w, h)
    ctx.fillStyle = '#111111'
    if (this.format === 'qr' || this.format === 'datamatrix') {
      const n = 21
      const cell = Math.min(w, h) / n
      // Patrón pseudoaleatorio estable a partir del contenido.
      let seed = [...this.data].reduce((a, c) => (a * 31 + c.charCodeAt(0)) >>> 0, 7)
      for (let y = 0; y < n; y++) {
        for (let x = 0; x < n; x++) {
          seed = (seed * 1103515245 + 12345) >>> 0
          const finder = (x < 7 && y < 7) || (x > 13 && y < 7) || (x < 7 && y > 13)
          const on = finder ? (x % 6 === 0 || y % 6 === 0 || (x % 14 > 1 && x % 14 < 5 && y % 14 > 1 && y % 14 < 5)) : (seed >> 16) % 2 === 0
          if (on) ctx.fillRect(-w / 2 + x * cell, -h / 2 + y * cell, cell, cell)
        }
      }
    }
    else {
      let x = -w / 2
      let i = 0
      while (x < w / 2) {
        const bw = ((i * 7) % 3 + 1) * Math.max(1, w / 120)
        if (i % 2 === 0) ctx.fillRect(x, -h / 2, bw, h * 0.8)
        x += bw
        i++
      }
      ctx.font = `${Math.max(6, h * 0.14)}px sans-serif`
      ctx.textAlign = 'center'
      ctx.fillText(this.data.slice(0, 24), 0, h / 2 - 1)
    }
    ctx.restore()
  }
}

let registered = false
export function registerFabricObjects(): void {
  if (registered) return
  classRegistry.setClass(BarcodeObject, 'barcode')
  classRegistry.setClass(BarcodeObject, 'Barcode')
  registered = true
}

/** Propiedades propias que se serializan con el lienzo (`canvas.toObject(EXTRA_PROPS)`). */
export const EXTRA_PROPS = ['autoFit', 'wordWrap', 'format', 'data']
