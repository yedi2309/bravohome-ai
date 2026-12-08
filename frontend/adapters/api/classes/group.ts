import { route } from '../http-client'
import type {
  ExportResponse, GroupRequest, GroupResponse, GroupStatisticsResponse, InvitationCreatedResponse,
  InvitationRequest, InvitationResponse, MemberResponse, OrganizerTotalResponse, ValueOverTimeResponse,
} from '../types/data-contracts'
import { BaseAPI } from './base'

/** Colecciones (grupos), miembros e invitaciones (sección 4.3 C). */
export class GroupAPI extends BaseAPI {
  /** Colecciones del usuario; no necesita X-Tenant. */
  all() {
    return this.http.get<GroupResponse[]>('/v1/groups/all')
  }

  get() {
    return this.http.get<GroupResponse>('/v1/groups')
  }

  create(body: GroupRequest) {
    return this.http.post<GroupResponse>('/v1/groups', body)
  }

  update(body: GroupRequest) {
    return this.http.put<GroupResponse>('/v1/groups', body)
  }

  delete() {
    return this.http.delete('/v1/groups')
  }

  members() {
    return this.http.get<MemberResponse[]>('/v1/groups/members')
  }

  removeMember(userId: string) {
    return this.http.delete(route('/v1/groups/members/{user_id}', { user_id: userId }))
  }

  invitations() {
    return this.http.get<InvitationResponse[]>('/v1/groups/invitations')
  }

  createInvitation(body: InvitationRequest = {}) {
    return this.http.post<InvitationCreatedResponse>('/v1/groups/invitations', body)
  }

  deleteInvitation(id: string) {
    return this.http.delete(route('/v1/groups/invitations/{id}', { id }))
  }

  /** Acepta una invitación (auto-join `?token=` del layout). */
  acceptInvitation(token: string) {
    return this.http.post<GroupResponse>(route('/v1/groups/invitations/{token}', { token }))
  }
}

/** KPIs del dashboard (StatCard) y totales por organizador. */
export class StatsAPI extends BaseAPI {
  group() {
    return this.http.get<GroupStatisticsResponse>('/v1/groups/statistics')
  }

  locations() {
    return this.http.get<OrganizerTotalResponse[]>('/v1/groups/statistics/locations')
  }

  tags() {
    return this.http.get<OrganizerTotalResponse[]>('/v1/groups/statistics/tags')
  }

  /** Valor de compra acumulado entre dos fechas "YYYY-MM-DD". */
  purchasePrice(start?: string, end?: string) {
    return this.http.get<ValueOverTimeResponse>('/v1/groups/statistics/purchase-price', { query: { start, end } })
  }
}

/** Backups ZIP: exportación e importación asíncronas con progreso por WS. */
export class BackupsAPI extends BaseAPI {
  list() {
    return this.http.get<ExportResponse[]>('/v1/group/exports')
  }

  get(id: string) {
    return this.http.get<ExportResponse>(route('/v1/group/exports/{id}', { id }))
  }

  create() {
    return this.http.post<ExportResponse>('/v1/group/exports')
  }

  delete(id: string) {
    return this.http.delete(route('/v1/group/exports/{id}', { id }))
  }

  downloadUrl(id: string) {
    return this.http.url(route('/v1/group/exports/{id}/download', { id }))
  }

  /** Restaura un backup en la colección activa (solo propietario). */
  restore(file: Blob) {
    const form = new FormData()
    form.append('file', file)
    return this.http.form<ExportResponse>('/v1/group/import', form)
  }
}
