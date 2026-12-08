import { BarcodeFormat, BrowserMultiFormatReader, DecodeHintType, NotFoundException } from '@zxing/library'
import { shallowRef } from 'vue'
import { usePorts } from '../../application/container'

/**
 * Escáner modal con `@zxing/library` (sección 5.4.4): lista las cámaras,
 * recuerda la última usada en `bravohome:lastUsedDeviceId` y decodifica QR y
 * códigos de barras de forma continua sobre un `<video>`.
 */
export const LAST_DEVICE_KEY = 'bravohome:lastUsedDeviceId'

const FORMATS = [
  BarcodeFormat.QR_CODE, BarcodeFormat.DATA_MATRIX, BarcodeFormat.EAN_13, BarcodeFormat.EAN_8,
  BarcodeFormat.UPC_A, BarcodeFormat.UPC_E, BarcodeFormat.CODE_128, BarcodeFormat.CODE_39, BarcodeFormat.CODE_93,
]

export interface ScanHit { text: string, format: string }

export function useBarcodeScanner() {
  const { storage } = usePorts()
  const devices = shallowRef<MediaDeviceInfo[]>([])
  const deviceId = shallowRef<string | null>(storage.get(LAST_DEVICE_KEY))
  const error = shallowRef<'unsupported' | 'denied' | 'nocamera' | null>(null)
  const hints = new Map<DecodeHintType, unknown>([[DecodeHintType.POSSIBLE_FORMATS, FORMATS], [DecodeHintType.TRY_HARDER, true]])
  let reader: BrowserMultiFormatReader | null = null

  async function start(video: HTMLVideoElement, onHit: (hit: ScanHit) => void): Promise<void> {
    stop()
    error.value = null
    if (!globalThis.navigator?.mediaDevices?.getUserMedia) {
      error.value = 'unsupported'
      return
    }
    reader = new BrowserMultiFormatReader(hints, 300)
    try {
      devices.value = await reader.listVideoInputDevices()
      if (devices.value.length === 0) {
        error.value = 'nocamera'
        return
      }
      if (deviceId.value && !devices.value.some(d => d.deviceId === deviceId.value)) deviceId.value = null
      // Sin preferencia: la cámara trasera si se identifica por su nombre.
      const fallback = devices.value.find(d => /back|rear|environment|trasera/i.test(d.label)) ?? devices.value.at(-1)
      const id = deviceId.value ?? fallback?.deviceId ?? null
      await reader.decodeFromVideoDevice(id, video, (result, err) => {
        if (result) onHit({ text: result.getText(), format: BarcodeFormat[result.getBarcodeFormat()] ?? 'UNKNOWN' })
        else if (err && !(err instanceof NotFoundException)) {
          // Fotogramas sin código: se ignoran.
        }
      })
    }
    catch (err) {
      error.value = (err as Error).name === 'NotAllowedError' ? 'denied' : 'nocamera'
    }
  }

  function selectDevice(id: string) {
    deviceId.value = id
    storage.set(LAST_DEVICE_KEY, id)
  }

  function stop() {
    reader?.reset()
    reader = null
  }

  return { devices, deviceId, error, start, stop, selectDevice }
}
