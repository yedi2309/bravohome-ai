import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { makePhoto, withDataUrlPhotos } from './photos'

const toBlob = (u: string) => {
  if (u.includes('broken')) throw new Error('invalid')
  return new Blob([u], { type: 'image/jpeg' })
}

describe('withDataUrlPhotos', () => {
  beforeEach(() => {
    vi.spyOn(URL, 'createObjectURL').mockImplementation(() => 'blob:test')
  })
  afterEach(() => vi.restoreAllMocks())

  it('marks only the first new photo as primary when there is none', () => {
    // Arrange
    const urls = ['data:image/jpeg;base64,AA', 'data:image/jpeg;base64,BB']

    // Act
    const r = withDataUrlPhotos([], urls, false, toBlob)

    // Assert
    expect(r.map(p => p.primary)).toEqual([true, false])
  })

  it('keeps the existing primary photo', () => {
    // Arrange
    const existing = [makePhoto(new Blob(['x']), true)]

    // Act
    const fromList = withDataUrlPhotos(existing, ['data:image/png;base64,AA'], false, toBlob)
    const fromEntity = withDataUrlPhotos([], ['data:image/png;base64,AA'], true, toBlob)

    // Assert
    expect(fromList.map(p => p.primary)).toEqual([true, false])
    expect(fromEntity.map(p => p.primary)).toEqual([false])
  })

  it('skips non-image and undecodable data URLs', () => {
    // Act
    const r = withDataUrlPhotos([], ['data:text/html;base64,AA', 'data:image/jpeg;base64,broken', 'data:image/jpeg;base64,OK'], false, toBlob)

    // Assert
    expect(r).toHaveLength(1)
    expect(r[0]!.primary).toBe(true)
  })
})
