import { route } from '../http-client'
import type {
  AISettingsResponse, APIKeyCreatedResponse, APIKeyRequest, APIKeyResponse, APISummary, ChangePasswordRequest, Currency,
  ForgotPasswordRequest, LoginRequest, RegisterRequest, ResetPasswordRequest, TokenResponse,
  UpdateAISettingsRequest, UpdateUserRequest, UserResponse,
} from '../types/data-contracts'
import { BaseAPI } from './base'

/**
 * Autenticación, perfil, preferencias y API keys (sección 4.3 B). Las
 * respuestas de login traen tokens, pero la SPA no los guarda: la sesión
 * viaja en la cookie HttpOnly `bh.auth.token`.
 */
export class UserAPI extends BaseAPI {
  status() {
    return this.http.get<APISummary>('/v1/status', { silent: true })
  }

  currencies() {
    return this.http.get<Currency[]>('/v1/currencies', { silent: true })
  }

  async login(body: LoginRequest): Promise<void> {
    await this.http.post<TokenResponse>('/v1/users/login', body, { silent: true })
  }

  register(body: RegisterRequest) {
    return this.http.post('/v1/users/register', body, { silent: true })
  }

  forgotPassword(body: ForgotPasswordRequest) {
    return this.http.post('/v1/users/forgot-password', body, { silent: true })
  }

  resetPassword(body: ResetPasswordRequest) {
    return this.http.post('/v1/users/reset-password', body, { silent: true })
  }

  /** URL del inicio de sesión OIDC (navegación completa, no fetch). */
  oidcLoginUrl() {
    return this.http.url('/v1/users/login/oidc')
  }

  logout() {
    return this.http.post('/v1/users/logout', undefined, { silent: true })
  }

  logoutAll() {
    return this.http.post('/v1/users/logout/all')
  }

  async refresh(): Promise<void> {
    await this.http.get<TokenResponse>('/v1/users/refresh')
  }

  self(silent = false) {
    return this.http.get<UserResponse>('/v1/users/self', { silent })
  }

  update(body: UpdateUserRequest) {
    return this.http.put<UserResponse>('/v1/users/self', body)
  }

  deleteAccount() {
    return this.http.delete('/v1/users/self')
  }

  changePassword(body: ChangePasswordRequest) {
    return this.http.put('/v1/users/self/change-password', body)
  }

  settings() {
    return this.http.get<Record<string, unknown>>('/v1/users/self/settings')
  }

  saveSettings(settings: Record<string, unknown>) {
    return this.http.put('/v1/users/self/settings', settings)
  }

  apiKeys() {
    return this.http.get<APIKeyResponse[]>('/v1/users/self/api-keys')
  }

  createApiKey(body: APIKeyRequest) {
    return this.http.post<APIKeyCreatedResponse>('/v1/users/self/api-keys', body)
  }

  deleteApiKey(id: string) {
    return this.http.delete(route('/v1/users/self/api-keys/{id}', { id }))
  }

  /** Claves de IA externa del usuario: solo su estado, nunca las claves (ADR-021). */
  aiSettings() {
    return this.http.get<AISettingsResponse>('/v1/users/self/ai')
  }

  /** En claves y modelos, un campo ausente no cambia y "" lo borra. */
  updateAiSettings(body: UpdateAISettingsRequest) {
    return this.http.put<AISettingsResponse>('/v1/users/self/ai', body)
  }
}
