import { describe, expect, it } from 'vitest'
import {
  autofitFontSize, checkEmbeddedImage, clampCopies, clampSnap, clampZoom, detectUnit, dotsPerModule, estimateModules,
  fillPlaceholders, fromPx, History, move, PLACEHOLDERS, toPx, unknownPlaceholders,
} from './labels'
import { DEFAULT_LOCATION_ICON, LOCATION_ICONS, matchLocationIcon, parseIconRef, searchCatalog } from './location-icons'
import {
  BLE_MTU, buildPrintFrames, CMD, frame, HEAD_BYTES, isInk, mmToDots, parseFrame, parseStatus, rasterize, rleDecode,
  rleEncode, xorChecksum,
} from './supvan'

describe('label editor rules', () => {
  it('converts physical units at 96 DPI', () => {
    expect(toPx(25.4, 'mm')).toBeCloseTo(96)
    expect(toPx(1, 'in')).toBe(96)
    expect(fromPx(96, 'mm')).toBeCloseTo(25.4)
  })

  it('detects inches only for imperial regions', () => {
    expect(detectUnit('en-US')).toBe('in')
    expect(detectUnit('es-ES')).toBe('mm')
    expect(detectUnit('en')).toBe('mm')
  })

  it('has the 17 placeholders and fills only known ones', () => {
    expect(PLACEHOLDERS).toHaveLength(17)
    expect(fillPlaceholders('{{name}} #{{ asset_id }} {{evil}}', { name: 'Drill', asset_id: '000-001' }))
      .toBe('Drill #000-001 {{evil}}')
    expect(unknownPlaceholders('{{name}} {{foo}} {{foo}}')).toEqual(['foo'])
  })

  it('autofits the largest size with a binary search', () => {
    let calls = 0
    const size = autofitFontSize((s) => {
      calls++
      return s <= 37
    })
    expect(size).toBe(37)
    expect(calls).toBeLessThanOrEqual(8)
    expect(autofitFontSize(() => false)).toBe(6)
    expect(autofitFontSize(() => true)).toBe(72)
  })

  it('clamps zoom, snap and copies to their ranges', () => {
    expect(clampZoom(10)).toBe(4)
    expect(clampZoom(0.1)).toBe(0.25)
    expect(clampSnap(1)).toBe(5)
    expect(clampSnap(80)).toBe(50)
    expect(clampCopies(0)).toBe(1)
    expect(clampCopies(1000)).toBe(100)
  })

  it('keeps at most 50 undo steps', () => {
    const h = new History('0')
    for (let i = 1; i <= 60; i++) h.push(String(i))
    let undos = 0
    while (h.undo() !== null) undos++
    expect(undos).toBe(50)
    expect(h.state).toBe('10')
    expect(h.redo()).toBe('11')
    h.push('x')
    expect(h.canRedo).toBe(false)
  })

  it('limits embedded images and warns about low barcode density', () => {
    expect(checkEmbeddedImage('image/png', 1000)).toBe('ok')
    expect(checkEmbeddedImage('image/svg+xml', 10)).toBe('type')
    expect(checkEmbeddedImage('image/jpeg', 600 * 1024)).toBe('size')
    // 50 px a 203 DPI ~ 106 puntos para un QR de 25 módulos: >2.
    expect(dotsPerModule(50, estimateModules('qr', 'x'), 203)).toBeGreaterThan(2)
    expect(dotsPerModule(20, estimateModules('code128', 'a long value 123456'), 203)).toBeLessThan(2)
  })

  it('moves list entries (drag to reorder)', () => {
    expect(move(['a', 'b', 'c'], 0, 2)).toEqual(['b', 'c', 'a'])
    expect(move(['a'], 0, 5)).toEqual(['a'])
  })
})

describe('location icons', () => {
  it('has more than 50 icons', () => {
    expect(LOCATION_ICONS.length).toBeGreaterThanOrEqual(50)
  })

  it('auto-assigns by multilingual keywords, preferring the longest match', () => {
    expect(matchLocationIcon('Cocina')).toBe('mdi:countertop')
    expect(matchLocationIcon('Kitchen drawer')).not.toBeNull()
    expect(matchLocationIcon('Garaje')).toBe('mdi:garage')
    expect(matchLocationIcon('Schlafzimmer')).toBe('mdi:bed')
    expect(matchLocationIcon('Baño principal')).toBe('mdi:shower')
    expect(matchLocationIcon('Barco')).toBe('mdi:sail-boat')
    expect(matchLocationIcon('Xyzzy')).toBeNull()
  })

  it('searches the catalog and parses icon references', () => {
    expect(searchCatalog('garden').map(d => d.icon)).toContain('mdi:tree')
    expect(searchCatalog('').length).toBe(LOCATION_ICONS.length)
    expect(parseIconRef('mdi:sofa')).toEqual({ kind: 'iconify', prefix: 'mdi', name: 'sofa' })
    expect(parseIconRef(`custom:${'a'.repeat(64)}.svg`)).toEqual({ kind: 'custom', file: `${'a'.repeat(64)}.svg` })
    expect(parseIconRef('custom:../../etc/passwd')).toEqual({ kind: 'none' })
    expect(parseIconRef(DEFAULT_LOCATION_ICON).kind).toBe('iconify')
  })
})

describe('Supvan T50M Pro protocol', () => {
  it('frames commands with little-endian length and XOR checksum', () => {
    const f = frame(CMD.SET_DENSITY, [3])
    expect([...f]).toEqual([0x7e, 0x5a, 0x09, 0x01, 0x00, 0x03, 0x09 ^ 0x01 ^ 0x03])
    expect(parseFrame(f)).toEqual({ cmd: 0x09, payload: Uint8Array.from([3]) })
    const bad = Uint8Array.from(f)
    bad[5] = 4
    expect(parseFrame(bad)).toBeNull()
    expect(xorChecksum([])).toBe(0)
  })

  it('parses the status reply', () => {
    expect(parseStatus(Uint8Array.from([87, 12, 0]))).toEqual({ battery: 87, tapeWidthMm: 12, error: 0 })
    expect(parseStatus(Uint8Array.from([1]))).toBeNull()
  })

  it('RLE encodes runs of at most 255 and round-trips', () => {
    const data = Uint8Array.from([...Array(300).fill(0), 1, 2, 2])
    const rle = rleEncode(data)
    expect([...rle]).toEqual([255, 0, 45, 0, 1, 1, 2, 2])
    expect(rleDecode(rle)).toEqual(data)
    expect(() => rleDecode([0, 1])).toThrow()
  })

  it('thresholds to 1 bit (gray < 128 and alpha > 128), centred on 384 dots', () => {
    expect(isInk(0, 0, 0, 255)).toBe(true)
    expect(isInk(0, 0, 0, 100)).toBe(false)
    expect(isInk(200, 200, 200, 255)).toBe(false)
    // Imagen de 8x1 negra: centrada en el cabezal -> bytes 23 y 24? (offset 188)
    const rgba = new Uint8Array(8 * 4).fill(0).map((_, i) => (i % 4 === 3 ? 255 : 0))
    const raster = rasterize(rgba, 8, 1)
    expect(raster).toHaveLength(HEAD_BYTES)
    const offset = (384 - 8) / 2
    expect(raster[offset >> 3]).toBe(0xff >> (offset & 7))
    expect(() => rasterize(rgba, 400, 1)).toThrow()
  })

  it('builds density, start, data chunks within the MTU and end with auto-cut', () => {
    const raster = new Uint8Array(HEAD_BYTES * 200).map((_, i) => i % 7)
    const frames = buildPrintFrames({ density: 9, autoCut: true, raster })
    expect(frames[0]![2]).toBe(CMD.SET_DENSITY)
    expect(frames[0]![5]).toBe(5) // densidad acotada a 1..5
    expect(frames[1]![2]).toBe(CMD.PRINT_START)
    expect(frames[1]![5]! | (frames[1]![6]! << 8)).toBe(200)
    const data = frames.slice(2, -1)
    expect(data.length).toBeGreaterThan(1)
    expect(data.every(f => f[2] === CMD.PRINT_DATA && f.length <= BLE_MTU && parseFrame(f) !== null)).toBe(true)
    const rle = data.flatMap(f => [...parseFrame(f)!.payload])
    expect(rleDecode(rle)).toEqual(raster)
    expect([...frames.at(-1)!.subarray(2, 6)]).toEqual([CMD.PRINT_END, 1, 0, 1])
    expect(mmToDots(48)).toBe(384)
  })
})
