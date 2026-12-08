import { HttpClient, type HttpClientOptions } from '../api/http-client'
import { createUserClient, type UserClient } from '../api/user-client'

/**
 * `useUserApi()` (sección 5.3): las 16 clases cliente sobre un HttpClient que
 * inyecta `X-Tenant` y aplica los interceptores 401/403. El composition root
 * crea la instancia con `createUserApi` y la registra con `provideUserApi`.
 */
export function createUserApi(opts: HttpClientOptions): UserClient {
  return createUserClient(new HttpClient(opts))
}

let instance: UserClient | null = null

export function provideUserApi(client: UserClient): void {
  instance = client
}

export function useUserApi(): UserClient {
  if (instance === null) throw new Error('user api not provided: missing composition root plugin')
  return instance
}
