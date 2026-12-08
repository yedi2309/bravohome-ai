/**
 * Protocolo de la impresora térmica Supvan T50M Pro (sección 5.4.6 y
 * secuencia 5). Es código puro: el driver Web Bluetooth
 * (`adapters/composables/use-supvan-printer.ts`) solo escribe las tramas que
 * genera este módulo.
 *
 * Trama: [0x7E, 0x5A, cmd, lenLo, lenHi, ...payload, xor], donde `xor` es el
 * XOR de cmd, longitud y payload.
 */
export const SUPVAN_SERVICE = '00010203-0405-0607-0809-0a0b0c0d1910'
export const SUPVAN_WRITE = '00010203-0405-0607-0809-0a0b0c0d2b10'
export const SUPVAN_NOTIFY = '00010203-0405-0607-0809-0a0b0c0d2b11'
export const BLE_MTU = 512

export const PRINTER_DPI = 203
export const HEAD_DOTS = 384
export const HEAD_BYTES = HEAD_DOTS / 8 // 48 bytes por fila
export const HEAD_MM = 48

export const CMD = {
  STATUS: 0x01,
  PRINT_START: 0x04,
  PRINT_DATA: 0x05,
  PRINT_END: 0x06,
  SET_DENSITY: 0x09,
} as const

const HEADER = [0x7e, 0x5a] as const
const MAX_PAYLOAD = 0xffff

export function xorChecksum(bytes: ArrayLike<number>): number {
  let x = 0
  for (let i = 0; i < bytes.length; i++) x ^= bytes[i]! & 0xff
  return x
}

export function frame(cmd: number, payload: ArrayLike<number> = []): Uint8Array {
  if (payload.length > MAX_PAYLOAD) throw new RangeError('payload too large')
  const out = new Uint8Array(payload.length + 6)
  out[0] = HEADER[0]
  out[1] = HEADER[1]
  out[2] = cmd & 0xff
  out[3] = payload.length & 0xff
  out[4] = (payload.length >> 8) & 0xff
  out.set(Array.from(payload, b => b & 0xff), 5)
  out[out.length - 1] = xorChecksum(out.subarray(2, out.length - 1))
  return out
}

/** Valida una trama recibida y devuelve comando y payload. */
export function parseFrame(bytes: Uint8Array): { cmd: number, payload: Uint8Array } | null {
  if (bytes.length < 6 || bytes[0] !== HEADER[0] || bytes[1] !== HEADER[1]) return null
  const len = bytes[3]! | (bytes[4]! << 8)
  if (bytes.length !== len + 6) return null
  if (xorChecksum(bytes.subarray(2, bytes.length - 1)) !== bytes[bytes.length - 1]) return null
  return { cmd: bytes[2]!, payload: bytes.slice(5, 5 + len) }
}

export interface PrinterStatus {
  /** Batería 0–100 %. */
  battery: number
  /** Ancho de cinta detectado en mm (0 si no hay cinta). */
  tapeWidthMm: number
  /** Código de error del cabezal (0 = listo). */
  error: number
}

/** Respuesta a CMD_STATUS: [battery, tapeWidthMm, error]. */
export function parseStatus(payload: Uint8Array): PrinterStatus | null {
  if (payload.length < 3) return null
  return { battery: Math.min(100, payload[0]!), tapeWidthMm: payload[1]!, error: payload[2]! }
}

/** RLE [count(1..255), byte]. */
export function rleEncode(data: ArrayLike<number>): Uint8Array {
  const out: number[] = []
  let i = 0
  while (i < data.length) {
    const b = data[i]! & 0xff
    let run = 1
    while (i + run < data.length && run < 255 && (data[i + run]! & 0xff) === b) run++
    out.push(run, b)
    i += run
  }
  return Uint8Array.from(out)
}

export function rleDecode(data: ArrayLike<number>): Uint8Array {
  if (data.length % 2 !== 0) throw new RangeError('invalid RLE stream')
  const out: number[] = []
  for (let i = 0; i < data.length; i += 2) {
    const count = data[i]!
    if (count === 0) throw new RangeError('invalid RLE run')
    for (let k = 0; k < count; k++) out.push(data[i + 1]!)
  }
  return Uint8Array.from(out)
}

/** Píxel RGBA a "negro" (gray < 128 y alfa > 128). */
export function isInk(r: number, g: number, b: number, a: number): boolean {
  const gray = 0.299 * r + 0.587 * g + 0.114 * b
  return gray < 128 && a > 128
}

/**
 * Convierte una imagen RGBA (ya escalada a 203 DPI, ancho ≤ 384) a filas de
 * 1 bit de 48 bytes, centradas en el cabezal. El bit más significativo es el
 * punto de la izquierda.
 */
export function rasterize(rgba: ArrayLike<number>, width: number, height: number): Uint8Array {
  if (width <= 0 || height <= 0 || width > HEAD_DOTS) throw new RangeError('image does not fit the print head')
  if (rgba.length < width * height * 4) throw new RangeError('pixel buffer too small')
  const out = new Uint8Array(height * HEAD_BYTES)
  const offset = Math.floor((HEAD_DOTS - width) / 2)
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const i = (y * width + x) * 4
      if (isInk(rgba[i]!, rgba[i + 1]!, rgba[i + 2]!, rgba[i + 3]!)) {
        const dot = offset + x
        out[y * HEAD_BYTES + (dot >> 3)]! |= 0x80 >> (dot & 7)
      }
    }
  }
  return out
}

/** mm a puntos de impresora (203 DPI). */
export function mmToDots(mm: number): number {
  return Math.round((mm / 25.4) * PRINTER_DPI)
}

export interface PrintJob {
  density: number
  autoCut: boolean
  /** Filas raster (48 bytes cada una). */
  raster: Uint8Array
}

/**
 * Secuencia completa de tramas: densidad, inicio, datos RLE en trozos que
 * caben en el MTU y fin (con corte automático). Cada trama de datos ocupa
 * como máximo `mtu` bytes.
 */
export function buildPrintFrames(job: PrintJob, mtu = BLE_MTU): Uint8Array[] {
  if (job.raster.length % HEAD_BYTES !== 0) throw new RangeError('raster must be whole rows')
  const density = Math.min(5, Math.max(1, Math.round(job.density)))
  const rows = job.raster.length / HEAD_BYTES
  const frames = [
    frame(CMD.SET_DENSITY, [density]),
    frame(CMD.PRINT_START, [rows & 0xff, (rows >> 8) & 0xff]),
  ]
  const rle = rleEncode(job.raster)
  // Cada trozo mantiene pares [count, byte] completos.
  const chunk = Math.max(2, (mtu - 6) - ((mtu - 6) % 2))
  for (let i = 0; i < rle.length; i += chunk) frames.push(frame(CMD.PRINT_DATA, rle.subarray(i, i + chunk)))
  frames.push(frame(CMD.PRINT_END, [job.autoCut ? 1 : 0]))
  return frames
}
