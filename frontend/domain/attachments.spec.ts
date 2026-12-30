import { describe, expect, it } from 'vitest'
import { isExternalLink, isExternalLinkUrl, MAX_EXTERNAL_URL_LENGTH } from './attachments'

describe('external link attachments', () => {
  it('recognises the link/url mime type', () => {
    expect(isExternalLink('link/url')).toBe(true)
    expect(isExternalLink('image/jpeg')).toBe(false)
  })

  it.each([
    'https://example.com/manual.pdf',
    'http://example.com',
    '  https://example.com/a?b=c#d  ',
  ])('accepts %s', (url) => {
    expect(isExternalLinkUrl(url)).toBe(true)
  })

  it.each([
    '',
    'example.com',
    'ftp://example.com/file',
    'javascript:alert(1)',
    'data:text/html,hi',
    'https://user:pass@example.com',
    'https://user@example.com',
    `https://example.com/${'a'.repeat(MAX_EXTERNAL_URL_LENGTH)}`,
  ])('rejects %s', (url) => {
    expect(isExternalLinkUrl(url)).toBe(false)
  })
})
