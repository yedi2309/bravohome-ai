import { toast } from 'vue-sonner'
import { ApiError } from '../../adapters/api/http-client'

type Translate = (key: string, values?: Record<string, unknown>) => string

/**
 * Mensaje legible de un error de API. Nunca muestra trazas ni cuerpos de
 * proveedores externos: solo el mensaje uniforme del backend.
 */
export function errorMessage(t: Translate, err: unknown): string {
  if (err instanceof ApiError) {
    if (err.isNetwork) return t('errors.network')
    if (err.status === 401) return t('errors.unauthorized')
    if (err.status === 403) return t('errors.forbidden')
    if (err.status === 429) return t('errors.rateLimited', { seconds: err.retryAfter ?? 60 })
    if (err.status === 413) return t('errors.tooLarge')
    if (err.status === 502) return t('errors.upstream')
    const fields = Object.entries(err.fields)
    if (fields.length > 0) return fields.map(([k, v]) => `${k}: ${v}`).join(' · ')
    if (err.message) return err.message
  }
  return t('errors.unknown')
}

export function notifyError(t: Translate, err: unknown): void {
  if ((err as Error)?.name === 'AbortError') return
  toast.error(errorMessage(t, err))
}

export function notifySuccess(message: string): void {
  toast.success(message)
}

/** Descarga un Blob como fichero (CSV, ZIP, PDF...). */
export function downloadBlob(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.rel = 'noopener'
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
