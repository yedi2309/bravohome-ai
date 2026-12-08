import { computed, shallowRef } from 'vue'
import { resetCollections } from '../../application/composables/use-collections'
import { resetCollectionStores } from '../../application/composables/use-store-events'
import { useViewPreferencesSync } from '../../application/composables/use-view-preferences-sync'
import type { APISummary, LoginRequest, UserResponse } from '../api/types/data-contracts'
import { clearSessionFlag, hasSession } from '../browser/cookies'
import { useServerEvents } from './use-server-events'
import { useUserApi } from './use-user-api'

/**
 * Sesión del usuario en la SPA. El token vive en la cookie HttpOnly
 * `bh.auth.token`, que la SPA nunca lee: aquí solo se guarda el perfil
 * (`user.self()`) y el estado público de la instancia (`/v1/status`).
 */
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

  /** Inicia sesión y arranca la sincronización de preferencias y eventos. */
  async function login(body: LoginRequest): Promise<UserResponse> {
    await api.user.login(body)
    const u = await reloadUser()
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
