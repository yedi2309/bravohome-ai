import { route } from '../http-client'
import type {
  AttachmentResponse, AttachmentUpdateRequest, DuplicateRequest, EntityCreateRequest, EntityListResponse,
  EntityPatchRequest, EntityResponse, EntityUpdateRequest, ExternalAttachmentRequest, FieldValuesResponse,
  ImportResultResponse, MaintenanceRequest, MaintenanceResponse, PathItemResponse, TreeNodeResponse,
} from '../types/data-contracts'
import { BaseAPI } from './base'

/** Parámetros de GET /v1/entities (los 14 filtros de /search). */
export interface EntityQuery {
  q?: string
  page?: number
  pageSize?: number
  tags?: string[]
  matchAllTags?: boolean
  negateTags?: boolean
  parentIds?: string[]
  entityTypeIds?: string[]
  isLocation?: boolean
  filterChildren?: boolean
  onlyWithPhoto?: boolean
  onlyWithoutPhoto?: boolean
  includeArchived?: boolean
  /** Filtros de campos personalizados "nombre=valor". */
  fields?: string[]
  orderBy?: string
  orderDirection?: 'asc' | 'desc'
}

export type AttachmentKind = 'photo' | 'manual' | 'warranty' | 'attachment' | 'receipt'

/** Entidades unificadas (artículos y ubicaciones), sección 4.3 D. */
export class ItemsAPI extends BaseAPI {
  list(query: EntityQuery = {}, signal?: AbortSignal) {
    return this.http.get<EntityListResponse>('/v1/entities', { query: { ...query }, signal })
  }

  get(id: string) {
    return this.http.get<EntityResponse>(route('/v1/entities/{id}', { id }))
  }

  create(body: EntityCreateRequest) {
    return this.http.post<EntityResponse>('/v1/entities', body)
  }

  update(id: string, body: EntityUpdateRequest) {
    return this.http.put<EntityResponse>(route('/v1/entities/{id}', { id }), body)
  }

  patch(id: string, body: EntityPatchRequest) {
    return this.http.patch<EntityResponse>(route('/v1/entities/{id}', { id }), body)
  }

  delete(id: string) {
    return this.http.delete(route('/v1/entities/{id}', { id }))
  }

  duplicate(id: string, body: DuplicateRequest = {}) {
    return this.http.post<EntityResponse>(route('/v1/entities/{id}/duplicate', { id }), body)
  }

  path(id: string) {
    return this.http.get<PathItemResponse[]>(route('/v1/entities/{id}/path', { id }))
  }

  tree(withItems = false) {
    return this.http.get<TreeNodeResponse[]>('/v1/entities/tree', { query: { withItems } })
  }

  fields() {
    return this.http.get<string[]>('/v1/entities/fields')
  }

  fieldValues(field: string) {
    return this.http.get<FieldValuesResponse>('/v1/entities/fields/values', { query: { field } })
  }

  maintenance(id: string, status?: string) {
    return this.http.get<MaintenanceResponse[]>(route('/v1/entities/{id}/maintenance', { id }), { query: { status } })
  }

  createMaintenance(id: string, body: MaintenanceRequest) {
    return this.http.post<MaintenanceResponse>(route('/v1/entities/{id}/maintenance', { id }), body)
  }

  uploadAttachment(id: string, file: Blob, opts: { name?: string, type?: AttachmentKind, primary?: boolean } = {}) {
    const form = new FormData()
    form.append('file', file)
    if (opts.name) form.append('name', opts.name)
    if (opts.type) form.append('type', opts.type)
    if (opts.primary !== undefined) form.append('primary', String(opts.primary))
    return this.http.form<AttachmentResponse>(route('/v1/entities/{id}/attachments', { id }), form)
  }

  addExternalAttachment(id: string, body: ExternalAttachmentRequest) {
    return this.http.post<AttachmentResponse>(route('/v1/entities/{id}/attachments/external', { id }), body)
  }

  updateAttachment(id: string, attachmentId: string, body: AttachmentUpdateRequest) {
    return this.http.put<AttachmentResponse>(route('/v1/entities/{id}/attachments/{attachment_id}', { id, attachment_id: attachmentId }), body)
  }

  deleteAttachment(id: string, attachmentId: string) {
    return this.http.delete(route('/v1/entities/{id}/attachments/{attachment_id}', { id, attachment_id: attachmentId }))
  }

  /**
   * URL de un adjunto para `<img src>`: el navegador envía la cookie de
   * sesión; `access_token` admite el token de rol attachments (assetMW).
   */
  attachmentUrl(id: string, attachmentId: string, attachmentToken?: string) {
    return this.http.url(route('/v1/entities/{id}/attachments/{attachment_id}', { id, attachment_id: attachmentId }), { access_token: attachmentToken })
  }

  importCsv(file: Blob) {
    const form = new FormData()
    form.append('csv', file)
    return this.http.form<ImportResultResponse>('/v1/entities/import', form)
  }

  exportCsv() {
    return this.http.blob('GET', '/v1/entities/export')
  }
}
