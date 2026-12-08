import { describe, expect, it } from 'vitest'
import {
  applyHomography, homographyToMatrix3d, lerpQuad, matrix3dCss, rectQuad, solveHomography, type Point, type Quad,
} from './homography'

const close = (a: Point, b: Point) => {
  expect(a.x).toBeCloseTo(b.x, 6)
  expect(a.y).toBeCloseTo(b.y, 6)
}

describe('solveHomography', () => {
  it('maps the four source corners onto the destination corners', () => {
    // Arrange: ficha de 200x120 px proyectada sobre un QR en perspectiva.
    const src = rectQuad(200, 120)
    const dst: Quad = [{ x: 310, y: 205 }, { x: 498, y: 236 }, { x: 471, y: 389 }, { x: 288, y: 344 }]

    // Act
    const h = solveHomography(src, dst)

    // Assert
    expect(h).not.toBeNull()
    src.forEach((p, i) => close(applyHomography(h!, p), dst[i]!))
  })

  it('preserves straight lines (midpoint of an edge stays on the projected edge)', () => {
    const dst: Quad = [{ x: 0, y: 0 }, { x: 100, y: 10 }, { x: 90, y: 90 }, { x: 5, y: 80 }]
    const h = solveHomography(rectQuad(1, 1), dst)!
    const mid = applyHomography(h, { x: 0.5, y: 0 })
    const cross = (dst[1].x - dst[0].x) * (mid.y - dst[0].y) - (dst[1].y - dst[0].y) * (mid.x - dst[0].x)
    expect(Math.abs(cross)).toBeLessThan(1e-6)
  })

  it('is the identity for identical quads', () => {
    const q = rectQuad(10, 10)
    expect(solveHomography(q, q)).toEqual([1, 0, 0, 0, 1, 0, 0, 0, 1].map(v => expect.closeTo(v, 9)))
  })

  it('handles a pure translation and scale', () => {
    const h = solveHomography(rectQuad(1, 1), rectQuad(4, 2).map(p => ({ x: p.x + 10, y: p.y + 20 })) as unknown as Quad)!
    close(applyHomography(h, { x: 0.25, y: 0.5 }), { x: 11, y: 21 })
  })

  it('returns null for degenerate quads (collinear points)', () => {
    const line: Quad = [{ x: 0, y: 0 }, { x: 1, y: 1 }, { x: 2, y: 2 }, { x: 3, y: 3 }]
    expect(solveHomography(rectQuad(1, 1), line)).toBeNull()
  })
})

describe('homographyToMatrix3d', () => {
  it('produces a column-major 4x4 that CSS applies as the same projection', () => {
    const dst: Quad = [{ x: 10, y: 20 }, { x: 120, y: 30 }, { x: 110, y: 140 }, { x: 5, y: 120 }]
    const h = solveHomography(rectQuad(50, 50), dst)!
    const m = homographyToMatrix3d(h)
    expect(m).toHaveLength(16)
    // CSS: [x', y', z', w'] = M · [x, y, 0, 1] con M en orden de columnas.
    const project = ({ x, y }: Point) => {
      const X = m[0]! * x + m[4]! * y + m[12]!
      const Y = m[1]! * x + m[5]! * y + m[13]!
      const W = m[3]! * x + m[7]! * y + m[15]!
      return { x: X / W, y: Y / W }
    }
    rectQuad(50, 50).forEach((p, i) => close(project(p), dst[i]!))
  })

  it('formats a matrix3d() string', () => {
    const css = matrix3dCss(solveHomography(rectQuad(1, 1), rectQuad(2, 2))!)
    expect(css).toMatch(/^matrix3d\((-?[\d.e-]+,){15}-?[\d.e-]+\)$/)
  })
})

describe('lerpQuad', () => {
  it('moves 60% of the way by default', () => {
    const a = rectQuad(0, 0)
    const b: Quad = [{ x: 10, y: 10 }, { x: 10, y: 10 }, { x: 10, y: 10 }, { x: 10, y: 10 }]
    expect(lerpQuad(a, b)[0]).toEqual({ x: 6, y: 6 })
    expect(lerpQuad(a, b, 1)[3]).toEqual({ x: 10, y: 10 })
  })
})
