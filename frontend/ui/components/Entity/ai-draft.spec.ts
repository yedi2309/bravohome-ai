import { describe, expect, it } from 'vitest'
import type { ProductSuggestionResponse } from '../../../adapters/api/types/data-contracts'
import { suggestionToDraft } from './ai-draft'

const suggestion = (over: Partial<ProductSuggestionResponse> = {}): ProductSuggestionResponse => ({
  name: 'Nintendo Switch', description: 'Consola', manufacturer: 'Nintendo', modelNumber: '', purchaseFrom: '',
  tags: ['Gaming'], sources: [], ...over,
} as ProductSuggestionResponse)

describe('suggestionToDraft', () => {
  it('usa la foto de la persona cuando la IA no trae foto de catálogo', () => {
    // Arrange
    const own = 'data:image/jpeg;base64,AAAA'

    // Act
    const draft = suggestionToDraft(suggestion(), own)

    // Assert
    expect(draft.imageBase64).toBe(own)
    expect(draft.name).toBe('Nintendo Switch')
    expect(draft.tags).toEqual(['Gaming'])
  })

  it('prefiere la foto de catálogo de la IA si existe', () => {
    // Arrange
    const catalog = 'data:image/png;base64,BBBB'

    // Act
    const draft = suggestionToDraft(suggestion({ imageBase64: catalog }), 'data:image/jpeg;base64,AAAA')

    // Assert
    expect(draft.imageBase64).toBe(catalog)
  })

  it('no inventa foto si no hay ninguna', () => {
    // Act
    const draft = suggestionToDraft(suggestion(), null)

    // Assert
    expect(draft.imageBase64).toBeUndefined()
  })
})
