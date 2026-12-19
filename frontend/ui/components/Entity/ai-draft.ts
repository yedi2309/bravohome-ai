import type { ProductSuggestionResponse } from '../../../adapters/api/types/data-contracts'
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
