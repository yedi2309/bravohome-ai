import { route } from '../http-client'
import type {
  EntityResponse, EntityTypeRequest, EntityTypeResponse, CreateFromTemplateRequest, TagRequest, TagResponse,
  TemplateRequest, TemplateResponse,
} from '../types/data-contracts'
import { BaseAPI } from './base'

/** Etiquetas jerárquicas (sección 4.3 E). */
export class TagsAPI extends BaseAPI {
  list() {
    return this.http.get<TagResponse[]>('/v1/tags')
  }

  get(id: string) {
    return this.http.get<TagResponse>(route('/v1/tags/{id}', { id }))
  }

  create(body: TagRequest) {
    return this.http.post<TagResponse>('/v1/tags', body)
  }

  update(id: string, body: TagRequest) {
    return this.http.put<TagResponse>(route('/v1/tags/{id}', { id }), body)
  }

  delete(id: string) {
    return this.http.delete(route('/v1/tags/{id}', { id }))
  }
}

/** Tipos de entidad (`isLocation` distingue ubicaciones de artículos). */
export class EntityTypesAPI extends BaseAPI {
  list() {
    return this.http.get<EntityTypeResponse[]>('/v1/entity-types')
  }

  create(body: EntityTypeRequest) {
    return this.http.post<EntityTypeResponse>('/v1/entity-types', body)
  }

  update(id: string, body: EntityTypeRequest) {
    return this.http.put<EntityTypeResponse>(route('/v1/entity-types/{id}', { id }), body)
  }

  delete(id: string) {
    return this.http.delete(route('/v1/entity-types/{id}', { id }))
  }
}

/** Plantillas de artículo. */
export class TemplatesAPI extends BaseAPI {
  list() {
    return this.http.get<TemplateResponse[]>('/v1/templates')
  }

  get(id: string) {
    return this.http.get<TemplateResponse>(route('/v1/templates/{id}', { id }))
  }

  create(body: TemplateRequest) {
    return this.http.post<TemplateResponse>('/v1/templates', body)
  }

  update(id: string, body: TemplateRequest) {
    return this.http.put<TemplateResponse>(route('/v1/templates/{id}', { id }), body)
  }

  delete(id: string) {
    return this.http.delete(route('/v1/templates/{id}', { id }))
  }

  createItem(id: string, body: CreateFromTemplateRequest = {}) {
    return this.http.post<EntityResponse>(route('/v1/templates/{id}/create-item', { id }), body)
  }
}
