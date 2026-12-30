import { describe, expect, it } from 'vitest'
import { iconifyToSvg, svgDataUrl, type IconifySet } from './iconify'

describe('iconifyToSvg', () => {
  const set: IconifySet = {
    prefix: 'mdi',
    width: 24,
    height: 24,
    icons: { sofa: { body: '<path d="M0 0"/>' } },
    aliases: { couch: { parent: 'sofa', hFlip: true }, loop: { parent: 'loop' } },
  }

  it('construye el SVG con la caja del conjunto', () => {
    // Arrange + Act
    const svg = iconifyToSvg(set, 'sofa')
    // Assert
    expect(svg).toBe('<svg xmlns="http://www.w3.org/2000/svg" width="1em" height="1em" viewBox="0 0 24 24"><path d="M0 0"/></svg>')
  })

  it('sigue los alias y aplica sus volteos', () => {
    expect(iconifyToSvg(set, 'couch')).toContain('<g transform="translate(24 0) scale(-1 1)"><path d="M0 0"/></g>')
  })

  it('devuelve null si el icono no existe o el alias es circular', () => {
    expect(iconifyToSvg(set, 'missing')).toBeNull()
    expect(iconifyToSvg(set, 'loop')).toBeNull()
    expect(iconifyToSvg({}, 'sofa')).toBeNull()
  })

  it('gira un cuarto de vuelta intercambiando la caja', () => {
    const r: IconifySet = { width: 20, height: 10, icons: { a: { body: '<path/>', rotate: 1 }, b: { body: '<path/>', hFlip: true, vFlip: true } } }
    expect(iconifyToSvg(r, 'a')).toContain('viewBox="0 0 10 20"><g transform="rotate(90 5 5)">')
    expect(iconifyToSvg(r, 'b')).toContain('<g transform="rotate(180 10 5)">')
  })
})

describe('svgDataUrl', () => {
  it('codifica el SVG como data URL', () => {
    expect(svgDataUrl('<svg a="#"/>')).toBe('data:image/svg+xml;charset=utf-8,%3Csvg%20a%3D%22%23%22%2F%3E')
  })
})
