import type { EntityResponse, EntityUpdateRequest, FieldRequest, FieldResponse } from './types/data-contracts'

/**
 * PUT /v1/entities/{id} reemplaza la entidad completa: estos mapeadores
 * parten de la respuesta actual para no perder campos al editar solo unos.
 */
export function toFieldRequest(f: FieldResponse): FieldRequest {
  const type = (['text', 'number', 'boolean', 'time'] as const).find(x => x === f.type) ?? 'text'
  return {
    id: f.id, name: f.name, description: f.description, type,
    textValue: f.textValue, numberValue: f.numberValue, booleanValue: f.booleanValue, timeValue: f.timeValue,
  }
}

const date = (v: string) => (v && !v.startsWith('0001-01-01') ? v.slice(0, 10) : '')

export function toUpdateRequest(e: EntityResponse): EntityUpdateRequest {
  return {
    name: e.name, description: e.description, assetId: e.assetId, archived: e.archived, entityTypeId: e.entityTypeId,
    icon: e.icon, importRef: e.importRef, insured: e.insured, lifetimeWarranty: e.lifetimeWarranty,
    locationId: e.locationId, parentId: e.parentId, manufacturer: e.manufacturer, modelNumber: e.modelNumber,
    serialNumber: e.serialNumber, notes: e.notes, quantity: e.quantity,
    purchaseDate: date(e.purchaseDate), purchaseFrom: e.purchaseFrom, purchasePrice: e.purchasePrice,
    soldDate: date(e.soldDate), soldNotes: e.soldNotes, soldPrice: e.soldPrice, soldTo: e.soldTo,
    warrantyDetails: e.warrantyDetails, warrantyExpires: date(e.warrantyExpires),
    syncChildEntityLocations: e.syncChildEntityLocations, tagIds: [...e.tagIds], fields: e.fields.map(toFieldRequest),
  }
}
