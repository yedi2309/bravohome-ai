/**
 * Adjuntos que son enlaces externos (mime `link/url`). Las reglas replican
 * las de `AddExternalLink` en el backend, que sigue siendo quien decide:
 * aquí solo sirven para no enviar un formulario que se va a rechazar.
 */
export const EXTERNAL_LINK_MIME = 'link/url'

/** Igual que `usecases.MaxExternalURLLength`. */
export const MAX_EXTERNAL_URL_LENGTH = 1024

/** Indica si un adjunto es un enlace externo (no tiene fichero). */
export function isExternalLink(mimeType: string): boolean {
  return mimeType === EXTERNAL_LINK_MIME
}

/** URL http(s) con host, sin credenciales y de 1024 caracteres como mucho. */
export function isExternalLinkUrl(raw: string): boolean {
  const s = raw.trim()
  if (s === '' || s.length > MAX_EXTERNAL_URL_LENGTH) return false
  let u: URL
  try {
    u = new URL(s)
  }
  catch {
    return false
  }
  return (u.protocol === 'http:' || u.protocol === 'https:') && u.hostname !== '' && u.username === '' && u.password === ''
}
