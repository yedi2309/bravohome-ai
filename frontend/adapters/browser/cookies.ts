/**
 * Cookies legibles por la SPA. El token de sesión (`bh.auth.token`) es
 * HttpOnly y nunca se lee; solo se consultan el indicador de sesión y el
 * token de rol attachments, que el backend emite sin HttpOnly a propósito.
 */
export const COOKIE_SESSION = 'bh.auth.session'
export const COOKIE_ATTACHMENT_TOKEN = 'bh.auth.attachment_token'

export function readCookie(name: string, source: string = globalThis.document?.cookie ?? ''): string | null {
  for (const part of source.split(';')) {
    const [k, ...v] = part.trim().split('=')
    if (k === name) {
      try {
        return decodeURIComponent(v.join('='))
      }
      catch {
        return null
      }
    }
  }
  return null
}

/** Indicador de sesión que usa el middleware `auth` (sección 5.2). */
export function hasSession(source?: string): boolean {
  return readCookie(COOKIE_SESSION, source) === 'true'
}

/** Borra el indicador tras un 401: la cookie HttpOnly ya no es válida. */
export function clearSessionFlag(doc: Pick<Document, 'cookie'> | undefined = globalThis.document): void {
  if (doc) doc.cookie = `${COOKIE_SESSION}=; Max-Age=0; Path=/; SameSite=Lax`
}
