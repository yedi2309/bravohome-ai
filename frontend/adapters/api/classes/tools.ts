import { route } from '../http-client'
import type {
  ActionResultResponse, BarcodeProductResponse, EntityListResponse, AILookupRequest, LocationIconRequest,
  LocationIconResponse, NotifierRequest, NotifierResponse, NotifierTestRequest, NotifierUpdateRequest,
  ImageCandidateResponse, ImageSearchRequest, PictureLookupRequest, ProductSuggestionResponse, WipeInventoryRequest,
} from '../types/data-contracts'
import { BaseAPI } from './base'

/** Acciones de mantenimiento de la colección (/collection/tools). */
export class ActionsAPI extends BaseAPI {
  ensureAssetIds() {
    return this.http.post<ActionResultResponse>('/v1/actions/ensure-asset-ids')
  }

  zeroItemTimeFields() {
    return this.http.post<ActionResultResponse>('/v1/actions/zero-item-time-fields')
  }

  ensureImportRefs() {
    return this.http.post<ActionResultResponse>('/v1/actions/ensure-import-refs')
  }

  setPrimaryPhotos() {
    return this.http.post<ActionResultResponse>('/v1/actions/set-primary-photos')
  }

  createMissingThumbnails() {
    return this.http.post<ActionResultResponse>('/v1/actions/create-missing-thumbnails')
  }

  /** Danger Zone: solo el propietario. */
  wipeInventory(body: WipeInventoryRequest) {
    return this.http.post<ActionResultResponse>('/v1/actions/wipe-inventory', body)
  }
}

/** Resolución de Asset ID: 0 -> /home, 1 -> /item/:id, N -> desambiguación. */
export class AssetsAPI extends BaseAPI {
  get(assetId: string) {
    return this.http.get<EntityListResponse>(route('/v1/assets/{id}', { id: assetId }))
  }
}

/** Reportes descargables. */
export class ReportsAPI extends BaseAPI {
  billOfMaterials() {
    return this.http.blob('GET', '/v1/reporting/bill-of-materials')
  }
}

/** Notificadores Shoutrrr de la colección. */
export class NotifiersAPI extends BaseAPI {
  list() {
    return this.http.get<NotifierResponse[]>('/v1/notifiers')
  }

  create(body: NotifierRequest) {
    return this.http.post<NotifierResponse>('/v1/notifiers', body)
  }

  update(id: string, body: NotifierUpdateRequest) {
    return this.http.put<NotifierResponse>(route('/v1/notifiers/{id}', { id }), body)
  }

  delete(id: string) {
    return this.http.delete(route('/v1/notifiers/{id}', { id }))
  }

  test(body: NotifierTestRequest) {
    return this.http.post('/v1/notifiers/test', body)
  }
}

/** Búsqueda por código de barras e IA integrada (Gemini + Cloud Vision). */
export class ProductsAPI extends BaseAPI {
  searchFromBarcode(productEAN: string) {
    return this.http.get<BarcodeProductResponse[]>('/v1/products/search-from-barcode', { query: { productEAN } })
  }

  aiLookup(body: AILookupRequest, signal?: AbortSignal) {
    return this.http.post<ProductSuggestionResponse>('/v1/products/ai-lookup', body, { signal })
  }

  pictureLookup(body: PictureLookupRequest, signal?: AbortSignal) {
    return this.http.post<ProductSuggestionResponse>('/v1/products/picture-lookup', body, { signal })
  }

  imageSearch(body: ImageSearchRequest, signal?: AbortSignal) {
    return this.http.post<ImageCandidateResponse[]>('/v1/products/image-search', body, { signal })
  }
}

/** Iconos personalizados de ubicación (Iconify o subida sanitizada). */
export class LocationIconsAPI extends BaseAPI {
  create(body: LocationIconRequest) {
    return this.http.post<LocationIconResponse>('/v1/location-icons', body)
  }

  url(file: string) {
    return this.http.url(route('/v1/location-icons/{file}', { file }))
  }
}
