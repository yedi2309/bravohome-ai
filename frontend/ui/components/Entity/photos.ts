/** Foto pendiente de subir (aún no existe la entidad). */
export interface PendingPhoto { id: number, file: Blob, url: string, primary: boolean }

let seq = 0

export function makePhoto(file: Blob, primary = false): PendingPhoto {
  return { id: ++seq, file, url: URL.createObjectURL(file), primary }
}

/**
 * Añade fotos elegidas (data URL) a la lista. La primera pasa a ser la
 * principal si todavía no hay ninguna; las que no se pueden decodificar se
 * ignoran.
 */
export function withDataUrlPhotos(list: readonly PendingPhoto[], dataUrls: readonly string[], hasPrimary: boolean, toBlob: (dataUrl: string) => Blob): PendingPhoto[] {
  let primary = hasPrimary || list.some(p => p.primary)
  const added: PendingPhoto[] = []
  for (const u of dataUrls) {
    if (!u.startsWith('data:image/')) continue
    try {
      added.push(makePhoto(toBlob(u), !primary))
      primary = true
    }
    catch {
      // Imagen inválida: se ignora.
    }
  }
  return [...list, ...added]
}
