/**
 * Utilidades de imagen del navegador: lectura como data URL (paneles de IA,
 * imágenes embebidas en etiquetas, iconos) y rotación en cliente antes de
 * subir una foto (sección 5.4.1, `PhotoUploader`).
 */
export function readAsDataUrl(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(String(r.result))
    r.onerror = () => reject(r.error ?? new Error('read failed'))
    r.readAsDataURL(file)
  })
}

/**
 * Reduce y recomprime una foto para la IA (máx. `max` px de lado, JPEG): el
 * backend acepta hasta 8 MB, pero una imagen más pequeña es más rápida y
 * suficiente para identificar el objeto.
 */
export async function downscaleToDataUrl(file: Blob, max = 1600, quality = 0.85): Promise<string> {
  const bmp = await createImageBitmap(file)
  const scale = Math.min(1, max / Math.max(bmp.width, bmp.height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.round(bmp.width * scale)
  canvas.height = Math.round(bmp.height * scale)
  canvas.getContext('2d')!.drawImage(bmp, 0, 0, canvas.width, canvas.height)
  bmp.close()
  return canvas.toDataURL('image/jpeg', quality)
}

/** Gira una imagen 90° en sentido horario y la devuelve como JPEG/PNG. */
export async function rotate90(file: Blob, turns = 1): Promise<Blob> {
  const bmp = await createImageBitmap(file)
  const t = ((turns % 4) + 4) % 4
  const canvas = document.createElement('canvas')
  const swap = t % 2 === 1
  canvas.width = swap ? bmp.height : bmp.width
  canvas.height = swap ? bmp.width : bmp.height
  const ctx = canvas.getContext('2d')!
  ctx.translate(canvas.width / 2, canvas.height / 2)
  ctx.rotate((t * Math.PI) / 2)
  ctx.drawImage(bmp, -bmp.width / 2, -bmp.height / 2)
  bmp.close()
  const type = file.type === 'image/png' ? 'image/png' : 'image/jpeg'
  return new Promise((resolve, reject) => canvas.toBlob(b => (b ? resolve(b) : reject(new Error('encode failed'))), type, 0.92))
}

/** Convierte un data URL base64 en Blob (foto propuesta por la IA). */
export function dataUrlToBlob(dataUrl: string): Blob {
  const m = /^data:([^;,]+)(;base64)?,(.*)$/s.exec(dataUrl)
  if (!m) throw new Error('invalid data URL')
  const bytes = m[2] ? Uint8Array.from(atob(m[3]!), c => c.charCodeAt(0)) : new TextEncoder().encode(decodeURIComponent(m[3]!))
  return new Blob([bytes], { type: m[1] })
}
