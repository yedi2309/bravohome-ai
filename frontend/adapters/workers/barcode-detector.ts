/// <reference lib="webworker" />
/**
 * Web Worker del escáner AR (sección 5.4.4): detecta códigos QR con
 * `BarcodeDetector({ formats: ["qr_code"] })` sobre cada `ImageBitmap` que
 * le envía la página (~20 fps). Usa el detector nativo si el navegador lo
 * tiene y, si no, el polyfill WASM de zxing servido desde el propio origen
 * (sin CDN: la CSP solo permite 'self' y 'wasm-unsafe-eval').
 */
import { BarcodeDetector as Ponyfill, prepareZXingModule } from 'barcode-detector/ponyfill'
import wasmUrl from 'zxing-wasm/reader/zxing_reader.wasm?url'

interface DetectRequest { id: number, bitmap: ImageBitmap }
export interface DetectedCode { value: string, corners: { x: number, y: number }[] }
export interface DetectResponse { id: number, codes: DetectedCode[], error?: string }

interface Detector { detect(source: ImageBitmapSource): Promise<{ rawValue: string, cornerPoints: { x: number, y: number }[] }[]> }

let detector: Detector | null = null

async function getDetector(): Promise<Detector> {
  if (detector) return detector
  const Native = (globalThis as unknown as { BarcodeDetector?: { new(o: { formats: string[] }): Detector, getSupportedFormats(): Promise<string[]> } }).BarcodeDetector
  if (Native && (await Native.getSupportedFormats()).includes('qr_code')) {
    detector = new Native({ formats: ['qr_code'] })
  }
  else {
    prepareZXingModule({
      overrides: { locateFile: (path: string, prefix: string) => (path.endsWith('.wasm') ? wasmUrl : prefix + path) },
    })
    detector = new Ponyfill({ formats: ['qr_code'] }) as unknown as Detector
  }
  return detector
}

const scope = self as unknown as DedicatedWorkerGlobalScope

scope.onmessage = async (e: MessageEvent<DetectRequest>) => {
  const { id, bitmap } = e.data
  try {
    const found = await (await getDetector()).detect(bitmap)
    const codes = found.slice(0, 10).map(f => ({
      value: String(f.rawValue).slice(0, 2048),
      corners: f.cornerPoints.slice(0, 4).map(p => ({ x: p.x, y: p.y })),
    })).filter(c => c.corners.length === 4)
    scope.postMessage({ id, codes } satisfies DetectResponse)
  }
  catch (err) {
    scope.postMessage({ id, codes: [], error: (err as Error).message } satisfies DetectResponse)
  }
  finally {
    bitmap.close()
  }
}
