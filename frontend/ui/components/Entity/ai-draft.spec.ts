import { describe, expect, it } from 'vitest'
import type { ProductSuggestionResponse } from '../../../adapters/api/types/data-contracts'
import { applyDraftFields, type DraftTarget, suggestionToDraft } from './ai-draft'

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

describe('applyDraftFields', () => {
  const known = [{ id: 't1', name: 'Electrónica' }, { id: 't2', name: 'Gaming' }]

  it('rellena los campos propuestos y asigna las etiquetas existentes sin duplicarlas', () => {
    // Arrange
    const form: DraftTarget = { name: 'Consola', description: '', manufacturer: '', tagIds: ['t2'] }

    // Act
    const unknown = applyDraftFields(form, {
      name: 'Nintendo Switch', description: 'Consola portátil', manufacturer: 'Nintendo', modelNumber: 'HAC-001',
      purchasePrice: 299, tags: ['electronica', 'GAMING', 'Portátil'],
    }, known)

    // Assert
    expect(form).toMatchObject({ name: 'Nintendo Switch', description: 'Consola portátil', manufacturer: 'Nintendo', modelNumber: 'HAC-001', purchasePrice: 299 })
    expect(form.tagIds).toEqual(['t2', 't1'])
    expect(unknown).toEqual(['Portátil'])
  })

  it('no borra lo que ya hay cuando la propuesta trae campos vacíos', () => {
    // Arrange
    const form: DraftTarget = { name: 'Taladro', manufacturer: 'Bosch', modelNumber: 'GSB 18V', purchasePrice: 120, tagIds: ['t1'] }

    // Act
    const unknown = applyDraftFields(form, { name: '', manufacturer: '', modelNumber: '', purchasePrice: null }, known)

    // Assert
    expect(form).toEqual({ name: 'Taladro', manufacturer: 'Bosch', modelNumber: 'GSB 18V', purchasePrice: 120, tagIds: ['t1'] })
    expect(unknown).toEqual([])
  })

  it('recorta el nombre y la descripción a los límites del formulario', () => {
    // Arrange
    const form: DraftTarget = { name: '' }

    // Act
    applyDraftFields(form, { name: 'n'.repeat(300), description: 'd'.repeat(1200) }, known)

    // Assert
    expect(form.name).toHaveLength(255)
    expect(form.description).toHaveLength(1000)
  })
})
