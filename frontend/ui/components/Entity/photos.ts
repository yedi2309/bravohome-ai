/** Foto pendiente de subir (aún no existe la entidad). */
export interface PendingPhoto { id: number, file: Blob, url: string, primary: boolean }

let seq = 0

export function makePhoto(file: Blob, primary = false): PendingPhoto {
  return { id: ++seq, file, url: URL.createObjectURL(file), primary }
}
