import type { ProductSuggestionResponse } from '../../../adapters/api/types/data-contracts'
import type { ProductDraft } from '../../composables/use-dialogs'

/** Propuesta de la IA a borrador del formulario (sin guardar nada). */
export function suggestionToDraft(s: ProductSuggestionResponse): ProductDraft {
  return {
    name: s.name, description: s.description, manufacturer: s.manufacturer, modelNumber: s.modelNumber,
    purchaseFrom: s.purchaseFrom, purchasePrice: s.purchasePrice, tags: s.tags, imageBase64: s.imageBase64,
  }
}
