import { shallowRef } from 'vue'
import type { PrinterSettings } from '../../domain/preferences'
import {
  buildPrintFrames, CMD, frame, HEAD_DOTS, mmToDots, parseFrame, parseStatus, rasterize, SUPVAN_NOTIFY, SUPVAN_SERVICE,
  SUPVAN_WRITE, type PrinterStatus,
} from '../../domain/supvan'

/**
 * Driver Web Bluetooth de la Supvan T50M Pro (sección 5.4.6, secuencia 5).
 * El protocolo (tramas, RLE, raster) está en `domain/supvan.ts`; aquí solo
 * se habla GATT y se rasteriza la etiqueta PNG del servidor con un canvas.
 */
type Characteristic = {
  writeValueWithoutResponse?(v: BufferSource): Promise<void>
  writeValue(v: BufferSource): Promise<void>
  startNotifications(): Promise<unknown>
  addEventListener(t: 'characteristicvaluechanged', l: (e: Event) => void): void
  value?: DataView
}
type Device = { name?: string, gatt?: { connected: boolean, connect(): Promise<{ getPrimaryService(s: string): Promise<{ getCharacteristic(c: string): Promise<Characteristic> }> }>, disconnect(): void }, addEventListener(t: 'gattserverdisconnected', l: () => void): void }
type Bluetooth = { requestDevice(o: { filters: { services: string[] }[], optionalServices?: string[] }): Promise<Device> }

const device = shallowRef<Device | null>(null)
const status = shallowRef<PrinterStatus | null>(null)
const state = shallowRef<'idle' | 'connecting' | 'ready' | 'printing' | 'error'>('idle')
let writer: Characteristic | null = null
let pendingStatus: ((s: PrinterStatus | null) => void) | null = null

export function isBluetoothSupported(): boolean {
  return typeof navigator !== 'undefined' && 'bluetooth' in navigator
}

export function useSupvanPrinter() {
  async function connect(): Promise<void> {
    const bt = (navigator as unknown as { bluetooth?: Bluetooth }).bluetooth
    if (!bt) throw new Error('Web Bluetooth not supported')
    state.value = 'connecting'
    try {
      const d = await bt.requestDevice({ filters: [{ services: [SUPVAN_SERVICE] }] })
      const server = await d.gatt!.connect()
      const service = await server.getPrimaryService(SUPVAN_SERVICE)
      writer = await service.getCharacteristic(SUPVAN_WRITE)
      const notify = await service.getCharacteristic(SUPVAN_NOTIFY)
      notify.addEventListener('characteristicvaluechanged', (e) => {
        const v = (e.target as unknown as Characteristic).value
        if (!v) return
        const f = parseFrame(new Uint8Array(v.buffer, v.byteOffset, v.byteLength))
        if (f?.cmd === CMD.STATUS) {
          status.value = parseStatus(f.payload)
          pendingStatus?.(status.value)
          pendingStatus = null
        }
      })
      await notify.startNotifications()
      d.addEventListener('gattserverdisconnected', () => {
        device.value = null
        writer = null
        state.value = 'idle'
      })
      device.value = d
      state.value = 'ready'
      await refreshStatus()
    }
    catch (err) {
      state.value = 'error'
      throw err
    }
  }

  async function write(bytes: Uint8Array): Promise<void> {
    if (!writer) throw new Error('printer not connected')
    const buf = bytes.slice().buffer
    if (writer.writeValueWithoutResponse) await writer.writeValueWithoutResponse(buf)
    else await writer.writeValue(buf)
  }

  /** Pide batería y cinta (CMD 0x01); espera la notificación hasta 2 s. */
  async function refreshStatus(): Promise<PrinterStatus | null> {
    const p = new Promise<PrinterStatus | null>((resolve) => {
      pendingStatus = resolve
      setTimeout(() => resolve(null), 2000)
    })
    await write(frame(CMD.STATUS))
    return p
  }

  /**
   * Imprime una imagen (URL del PNG renderizado por el servidor): la escala
   * a 203 DPI dentro del ancho de cinta, umbraliza a 1 bit y envía las
   * tramas en trozos del MTU.
   */
  async function printImage(url: string, settings: PrinterSettings): Promise<void> {
    state.value = 'printing'
    try {
      const img = await loadImage(url)
      const width = Math.min(HEAD_DOTS, mmToDots(Math.min(settings.tapeWidthMm, 48)))
      const height = settings.heightMm > 0
        ? mmToDots(settings.heightMm)
        : Math.max(1, Math.round(img.naturalHeight * (width / img.naturalWidth)))
      const canvas = document.createElement('canvas')
      canvas.width = width
      canvas.height = height
      const ctx = canvas.getContext('2d', { willReadFrequently: true })!
      ctx.fillStyle = '#fff'
      ctx.fillRect(0, 0, width, height)
      ctx.drawImage(img, 0, 0, width, height)
      const raster = rasterize(ctx.getImageData(0, 0, width, height).data, width, height)
      for (const f of buildPrintFrames({ density: settings.density, autoCut: settings.autoCut, raster })) await write(f)
      state.value = 'ready'
    }
    catch (err) {
      state.value = writer ? 'ready' : 'error'
      throw err
    }
  }

  function disconnect() {
    device.value?.gatt?.disconnect()
    device.value = null
    writer = null
    state.value = 'idle'
  }

  return { device, status, state, connect, refreshStatus, printImage, disconnect, supported: isBluetoothSupported() }
}

function loadImage(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image()
    img.onload = () => resolve(img)
    img.onerror = () => reject(new Error('label image failed to load'))
    img.src = url
  })
}
