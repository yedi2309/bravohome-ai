import { route } from '../http-client'
import type {
  LabelPresetResponse, LabelTemplateRequest, LabelTemplateResponse, PrintRequest, RenderAssetsRequest, RenderRequest,
} from '../types/data-contracts'
import { BaseAPI } from './base'

/** Plantillas de etiquetas, render PNG/PDF e impresión (sección 4.3 F). */
export class LabelTemplatesAPI extends BaseAPI {
  list() {
    return this.http.get<LabelTemplateResponse[]>('/v1/label-templates')
  }

  get(id: string) {
    return this.http.get<LabelTemplateResponse>(route('/v1/label-templates/{id}', { id }))
  }

  create(body: LabelTemplateRequest) {
    return this.http.post<LabelTemplateResponse>('/v1/label-templates', body)
  }

  update(id: string, body: LabelTemplateRequest) {
    return this.http.put<LabelTemplateResponse>(route('/v1/label-templates/{id}', { id }), body)
  }

  delete(id: string) {
    return this.http.delete(route('/v1/label-templates/{id}', { id }))
  }

  duplicate(id: string) {
    return this.http.post<LabelTemplateResponse>(route('/v1/label-templates/{id}/duplicate', { id }))
  }

  presets() {
    return this.http.get<LabelPresetResponse[]>('/v1/label-templates/presets')
  }

  barcodeFormats() {
    return this.http.get<string[]>('/v1/label-templates/barcode-formats')
  }

  /** Vista previa en vivo contra una entidad real. */
  preview(id: string, entityId?: string, signal?: AbortSignal) {
    return this.http.blob('GET', route('/v1/label-templates/{id}/preview', { id }), undefined, { query: { entityId }, signal })
  }

  render(id: string, body: RenderRequest) {
    return this.http.blob('POST', route('/v1/label-templates/{id}/render', { id }), body)
  }

  renderLocations(id: string, body: RenderRequest) {
    return this.http.blob('POST', route('/v1/label-templates/{id}/render-locations', { id }), body)
  }

  /** Hojas por rango de Asset ID (/reports/label-generator, 1–1000). */
  renderAssets(id: string, body: RenderAssetsRequest) {
    return this.http.blob('POST', route('/v1/label-templates/{id}/render-assets', { id }), body)
  }

  print(id: string, body: PrintRequest) {
    return this.http.post(route('/v1/label-templates/{id}/print', { id }), body)
  }

  printLocations(id: string, body: PrintRequest) {
    return this.http.post(route('/v1/label-templates/{id}/print-locations', { id }), body)
  }

  /** Etiqueta rápida PNG de una entidad o ubicación (<img src>). */
  quickLabelUrl(kind: 'entity' | 'item' | 'location' | 'asset', id: string, print = false) {
    return this.http.url(route('/v1/labelmaker/{kind}/{id}', { kind, id }), { print: print || undefined })
  }

  qrCodeUrl(data: string) {
    return this.http.url('/v1/qrcode', { data })
  }
}
