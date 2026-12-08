import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

/**
 * Test de arquitectura del frontend (equivalente a backend/internal/archtest):
 * la regla de dependencias de Clean Architecture se comprueba sobre los
 * imports reales de cada fichero, no solo con ESLint.
 *
 *   ui -> adapters -> application -> domain;  shared/ no depende de nadie.
 */
const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const LAYERS = ['domain', 'shared', 'application', 'adapters', 'ui'] as const
type Layer = (typeof LAYERS)[number]

/** Capas (y carpetas de recursos) que cada capa puede importar. */
const ALLOWED: Record<Layer, readonly string[]> = {
  domain: ['domain', 'shared'],
  shared: ['shared'],
  application: ['application', 'domain', 'shared'],
  adapters: ['adapters', 'application', 'domain', 'shared', 'locales'],
  ui: ['ui', 'adapters', 'application', 'domain', 'shared'],
}

/** Paquetes externos permitidos por capa (prefijos). domain/shared: ninguno. */
const PACKAGES: Record<Layer, readonly string[] | 'any'> = {
  domain: ['vitest'],
  shared: ['vitest'],
  application: ['vue', 'pinia', 'vitest'],
  adapters: 'any',
  ui: 'any',
}

export interface Violation { file: string, specifier: string, reason: string }

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name)
    return statSync(p).isDirectory() ? walk(p) : /\.(ts|vue)$/.test(name) ? [p] : []
  })
}

const IMPORT_RE = /(?:import|export)\s[^'"]*?from\s*['"]([^'"]+)['"]|import\s*['"]([^'"]+)['"]|import\(\s*['"]([^'"]+)['"]\s*\)/g

export function importsOf(source: string): string[] {
  return [...source.matchAll(IMPORT_RE)].map(m => (m[1] ?? m[2] ?? m[3])!)
}

function targetDir(file: string, specifier: string): string | null {
  if (specifier.startsWith('.')) return relative(ROOT, resolve(dirname(file), specifier)).split(sep)[0] ?? null
  const alias = /^(?:~~?|@@?)\/([^/]+)/.exec(specifier)
  return alias ? alias[1]! : null
}

export function check(layer: Layer, file: string, specifier: string): string | null {
  const dir = targetDir(file, specifier)
  if (dir !== null) {
    return ALLOWED[layer].includes(dir) ? null : `${layer}/ no puede depender de ${dir}/`
  }
  const allowed = PACKAGES[layer]
  if (allowed === 'any') return null
  const ok = allowed.some(p => specifier === p || specifier.startsWith(`${p}/`))
  return ok ? null : `${layer}/ no puede importar el paquete "${specifier}"`
}

describe('Clean Architecture (frontend)', () => {
  const files = LAYERS.flatMap(layer => walk(join(ROOT, layer)).map(file => ({ layer, file })))

  it('scans every layer', () => {
    for (const layer of LAYERS) {
      expect(files.some(f => f.layer === layer), `${layer}/ has no files`).toBe(true)
    }
  })

  it('respects the dependency rule in every import', () => {
    const violations: Violation[] = []
    for (const { layer, file } of files) {
      for (const specifier of importsOf(readFileSync(file, 'utf8'))) {
        const reason = check(layer, file, specifier)
        if (reason) violations.push({ file: relative(ROOT, file), specifier, reason })
      }
    }
    expect(violations).toEqual([])
  })

  it('the checker itself detects violations (not vacuous)', () => {
    const f = (l: string) => join(ROOT, l, 'x.ts')
    expect(check('domain', f('domain'), 'vue')).toMatch(/paquete/)
    expect(check('domain', f('domain'), '../application/ports')).toMatch(/application/)
    expect(check('application', f('application'), '~/adapters/api/http-client')).toMatch(/adapters/)
    expect(check('application', f('application'), '#app')).toMatch(/paquete/)
    expect(check('adapters', f('adapters'), '../ui/lib/utils')).toMatch(/ui/)
    expect(check('shared', f('shared'), '../domain/tags')).toMatch(/domain/)
    expect(check('ui', f('ui'), '../adapters/composables/use-user-api')).toBeNull()
    expect(importsOf(`import a from 'x'\nimport type { B } from "./y"\nexport { c } from '../z'\nimport './side'\nconst m = import('lazy')`))
      .toEqual(['x', './y', '../z', './side', 'lazy'])
  })

  it('ui never calls fetch, WebSocket or localStorage directly', () => {
    const offenders = files
      .filter(f => f.layer === 'ui' && !f.file.endsWith('.spec.ts'))
      .filter(f => /\b(fetch|XMLHttpRequest|new WebSocket|localStorage)\b/.test(readFileSync(f.file, 'utf8')))
      .map(f => relative(ROOT, f.file))
    expect(offenders).toEqual([])
  })

  it('no v-html anywhere (XSS, AGENT.md)', () => {
    const offenders = files.filter(f => f.file.endsWith('.vue') && readFileSync(f.file, 'utf8').includes('v-html'))
    expect(offenders.map(f => relative(ROOT, f.file))).toEqual([])
  })
})
