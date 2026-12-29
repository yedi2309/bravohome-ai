import { computed, shallowRef } from 'vue'
import { resetCollections } from '../../application/composables/use-collections'
import { resetCollectionStores } from '../../application/composables/use-store-events'
import { useViewPreferencesSync } from '../../application/composables/use-view-preferences-sync'
import { ApiError } from '../api/http-client'
import type { APISummary, LoginRequest, UserResponse } from '../api/types/data-contracts'
import { clearSessionFlag, hasSession } from '../browser/cookies'
import { useServerEvents } from './use-server-events'
import { useUserApi } from './use-user-api'

/**
 * Sesión del usuario en la SPA. El token vive en la cookie HttpOnly
 * `bh.auth.token`, que la SPA nunca lee: aquí solo se guarda el perfil
 * (`user.self()`) y el estado público de la instancia (`/v1/status`).
 */
/** El login fue aceptado pero el navegador no conserva la cookie de sesión. */
export class SessionCookieError extends Error {
  override name = 'SessionCookieError'
  constructor() {
    super('session cookie was not kept by the browser')
  }
}

const user = shallowRef<UserResponse | null>(null)
const status = shallowRef<APISummary | null>(null)
let userPromise: Promise<UserResponse> | null = null
let statusPromise: Promise<APISummary> | null = null

export function useSession() {
  const api = useUserApi()

  /** Perfil del usuario (deduplicado). Lanza si la sesión no es válida. */
  async function ensureUser(): Promise<UserResponse> {
    if (user.value) return user.value
    userPromise ??= api.user.self(true).then((u) => {
      user.value = u
      return u
    }).finally(() => {
      userPromise = null
    })
    return userPromise
  }

  async function reloadUser(): Promise<UserResponse> {
    user.value = null
    return ensureUser()
  }

  async function ensureStatus(): Promise<APISummary> {
    if (status.value) return status.value
    statusPromise ??= api.user.status().then((s) => {
      status.value = s
      return s
    }).finally(() => {
      statusPromise = null
    })
    return statusPromise
  }

  /**
   * Inicia sesión y arranca la sincronización de preferencias y eventos.
   * Si el servidor acepta las credenciales pero la petición siguiente llega
   * sin sesión, el navegador no ha guardado o no envía la cookie: lanza
   * SessionCookieError para no confundirlo con una contraseña errónea.
   */
  async function login(body: LoginRequest): Promise<UserResponse> {
    await api.user.login(body)
    let u: UserResponse
    try {
      u = await reloadUser()
    }
    catch (err) {
      // Solo un 401 de BravoHome indica que la cookie no llegó; uno ajeno
      // (un proxy delante) se propaga tal cual.
      if (err instanceof ApiError && err.status === 401 && err.fromBackend) throw new SessionCookieError()
      throw err
    }
    await useViewPreferencesSync().start().catch(() => undefined)
    return u
  }

  /** Cierra la sesión local y en el servidor; nunca lanza. */
  async function logout(): Promise<void> {
    await api.user.logout().catch(() => undefined)
    forget()
  }

  /** Limpia el estado local tras un logout o un 401. */
  function forget(): void {
    clearSessionFlag()
    user.value = null
    useServerEvents().disconnect()
    useViewPreferencesSync().stop()
    resetCollectionStores()
    resetCollections()
  }

  return {
    user,
    status,
    loggedIn: computed(() => user.value !== null),
    hasSessionCookie: hasSession,
    ensureUser,
    reloadUser,
    ensureStatus,
    login,
    logout,
    forget,
  }
}
