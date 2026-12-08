import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

/**
 * Contrato entre las clases cliente (adapters/api/classes) y el OpenAPI
 * publicado por el backend (docs/api/openapi.json, generado por swag v2 y
 * typegen). Si el backend cambia o elimina una ruta, este test falla antes de
 * que la SPA llegue a producción con una llamada rota.
 */
const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const spec = JSON.parse(readFileSync(resolve(ROOT, '../docs/api/openapi.json'), 'utf8')) as {
  openapi: string
  paths: Record<string, Record<string, unknown>>
}

const CLASSES = join(ROOT, 'adapters/api/classes')
const CALL_RE = /this\.http\.(get|post|put|patch|delete|form|url|blob)(?:<[\s\S]*?>)?\(\s*(?:'(GET|POST)',\s*)?(?:route\()?'(\/v1\/[^']*)'/g
const METHOD: Record<string, string> = { get: 'GET', post: 'POST', put: 'PUT', patch: 'PATCH', delete: 'DELETE', form: 'POST', url: 'GET' }

/** Operaciones que no llama ninguna clase: el WebSocket y la redirección OIDC. */
const NOT_CLIENT_CALLS = new Set(['GET /v1/ws/events', 'GET /v1/users/login/oidc/callback'])

const used = new Set<string>()
for (const name of readdirSync(CLASSES).filter(n => n.endsWith('.ts') && !n.endsWith('.spec.ts'))) {
  for (const m of readFileSync(join(CLASSES, name), 'utf8').matchAll(CALL_RE)) {
    used.add(`${m[2] ?? METHOD[m[1]!]} ${m[3]}`)
  }
}

const documented = new Set(Object.entries(spec.paths).flatMap(([p, ops]) => Object.keys(ops).map(m => `${m.toUpperCase()} ${p}`)))

describe('API client contract', () => {
  it('reads an OpenAPI 3 document', () => {
    expect(spec.openapi).toMatch(/^3\./)
    expect(used.size).toBeGreaterThan(50)
  })

  it('every client call targets a documented operation', () => {
    expect([...used].filter(op => !documented.has(op)).sort()).toEqual([])
  })

  it('every documented operation has a client method', () => {
    expect([...documented].filter(op => !used.has(op) && !NOT_CLIENT_CALLS.has(op)).sort()).toEqual([])
  })
})
