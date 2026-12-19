import type { ProductSuggestionResponse } from '../../../adapters/api/types/data-contracts'
import { fold } from '../../../domain/tree-state'
import type { ProductDraft } from '../../composables/use-dialogs'

/**
 * Propuesta de la IA a borrador del formulario (sin guardar nada). Si la IA
 * no trae foto de catálogo (el modelo local nunca la trae), se usa la foto
 * que hizo la persona (`ownPhoto`, data URL), que es la del objeto real.
 */
export function suggestionToDraft(s: ProductSuggestionResponse, ownPhoto?: string | null): ProductDraft {
  return {
    name: s.name, description: s.description, manufacturer: s.manufacturer, modelNumber: s.modelNumber,
    purchaseFrom: s.purchaseFrom, purchasePrice: s.purchasePrice, tags: s.tags, imageBase64: s.imageBase64 || ownPhoto || undefined,
  }
}

/** Campos de un formulario (alta o edición) que puede rellenar una propuesta. */
export interface DraftTarget {
  name: string
  description?: string
  manufacturer?: string
  modelNumber?: string
  purchaseFrom?: string
  purchasePrice?: number | null
  tagIds?: string[]
}

/**
 * Copia en el formulario los campos que trae la propuesta (los vacíos no
 * borran lo que ya hay) y asigna las etiquetas que ya existen, comparando sin
 * mayúsculas ni acentos. Devuelve los nombres de etiqueta que no existen,
 * para que la persona decida si crearlos. No guarda nada.
 */
export function applyDraftFields(target: DraftTarget, d: ProductDraft, known: readonly { id: string, name: string }[]): string[] {
  if (d.name) target.name = d.name.slice(0, 255)
  if (d.description) target.description = d.description.slice(0, 1000)
  if (d.manufacturer) target.manufacturer = d.manufacturer
  if (d.modelNumber) target.modelNumber = d.modelNumber
  if (d.purchaseFrom) target.purchaseFrom = d.purchaseFrom
  if (d.purchasePrice !== undefined && d.purchasePrice !== null) target.purchasePrice = d.purchasePrice
  if (!d.tags?.length) return []
  const byName = new Map(known.map(x => [fold(x.name), x.id]))
  const ids = d.tags.map(n => byName.get(fold(n))).filter((x): x is string => x !== undefined)
  target.tagIds = [...new Set([...(target.tagIds ?? []), ...ids])]
  return d.tags.filter(n => !byName.has(fold(n))).slice(0, 10)
}
