import type { DetectedCode, DetectResponse } from '../workers/barcode-detector'

/**
 * Cliente del Web Worker de detección QR (escáner AR). Una petición en vuelo
 * como máximo: si el worker va retrasado, el fotograma se descarta (no se
 * acumulan bitmaps en memoria).
 */
export interface QrDetector {
  /** Detecta en el fotograma; `null` si el worker sigue ocupado. */
  detect(bitmap: ImageBitmap): Promise<DetectedCode[] | null>
  terminate(): void
}

export function createQrDetector(): QrDetector {
  const worker = new Worker(new URL('../workers/barcode-detector.ts', import.meta.url), { type: 'module' })
  let seq = 0
  let pending: { id: number, resolve: (c: DetectedCode[]) => void } | null = null
  worker.onmessage = (e: MessageEvent<DetectResponse>) => {
    if (pending && e.data.id === pending.id) {
      pending.resolve(e.data.codes)
      pending = null
    }
  }
  return {
    detect(bitmap) {
      if (pending) {
        bitmap.close()
        return Promise.resolve(null)
      }
      const id = ++seq
      return new Promise((resolve) => {
        pending = { id, resolve }
        worker.postMessage({ id, bitmap }, [bitmap])
      })
    },
    terminate() {
      worker.terminate()
      pending?.resolve([])
      pending = null
    },
  }
}
