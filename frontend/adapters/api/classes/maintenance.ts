import { route } from '../http-client'
import type { MaintenanceRequest, MaintenanceResponse } from '../types/data-contracts'
import { BaseAPI } from './base'

export type MaintenanceStatus = 'scheduled' | 'completed' | 'both'

/** Mantenimiento de toda la colección (/maintenance). */
export class MaintenanceAPI extends BaseAPI {
  list(status?: MaintenanceStatus) {
    return this.http.get<MaintenanceResponse[]>('/v1/maintenance', { query: { status } })
  }

  update(id: string, body: MaintenanceRequest) {
    return this.http.put<MaintenanceResponse>(route('/v1/maintenance/{id}', { id }), body)
  }

  delete(id: string) {
    return this.http.delete(route('/v1/maintenance/{id}', { id }))
  }
}
