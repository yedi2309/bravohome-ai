import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { IntlMessageFormat } from 'intl-messageformat'
import { describe, expect, it } from 'vitest'
import en from '../locales/en.json'
import es from '../locales/es.json'

/**
 * Textos de la interfaz (AGENT.md): toda clave usada en ui/ existe en todos
 * los idiomas, los idiomas tienen las mismas claves y cada mensaje es ICU
 * válido. Las claves dinámicas (`t(\`tools.status.${s}\`)`) se comprueban
 * como patrón: al menos una clave debe encajar.
 */
const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const LOCALES: Record<string, unknown> = { es, en }

function flatten(obj: unknown, prefix = ''): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [k, v] of Object.entries(obj as Record<string, unknown>)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (typeof v === 'string') out[key] = v
    else Object.assign(out, flatten(v, key))
  }
  return out
}

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => {
    const p = join(dir, n)
    return statSync(p).isDirectory() ? walk(p) : /\.(vue|ts)$/.test(n) && !n.endsWith('.spec.ts') ? [p] : []
  })
}

const KEY = /^[a-zA-Z0-9]+(?:\.[a-zA-Z0-9_${}.\-[\]]+)+$/
function usedKeys(): Set<string> {
  const keys = new Set<string>()
  for (const file of walk(join(ROOT, 'ui'))) {
    const src = readFileSync(file, 'utf8')
    for (const m of src.matchAll(/\bt\(([^()]*(?:\([^()]*\)[^()]*)*)\)/g)) {
      for (const lit of m[1]!.matchAll(/['`]([^'`]+)['`]/g)) {
        if (KEY.test(lit[1]!)) keys.add(lit[1]!)
      }
    }
    for (const m of src.matchAll(/label: '([a-z]+\.[a-zA-Z.]+)'/g)) keys.add(m[1]!)
  }
  return keys
}

const flat = Object.fromEntries(Object.entries(LOCALES).map(([l, m]) => [l, flatten(m)]))

describe('i18n', () => {
  it('every locale has the same keys', () => {
    const base = Object.keys(flat.es!).sort()
    for (const [lang, msgs] of Object.entries(flat)) expect(Object.keys(msgs).sort(), lang).toEqual(base)
  })

  it('every key used in ui/ exists', () => {
    const keys = [...usedKeys()]
    expect(keys.length).toBeGreaterThan(400)
    const all = Object.keys(flat.es!)
    const missing = keys.filter((k) => {
      if (!k.includes('${')) return !(k in flat.es!)
      const re = new RegExp(`^${k.replace(/[.*+?^()|[\]\\]/g, '\\$&').replace(/\\?\$\{[^}]*\}/g, '[^.]+')}$`)
      return !all.some(a => re.test(a))
    })
    expect(missing).toEqual([])
  })

  it('every message is valid ICU', () => {
    for (const [lang, msgs] of Object.entries(flat)) {
      for (const [key, msg] of Object.entries(msgs)) {
        expect(() => new IntlMessageFormat(msg, lang), `${lang}:${key}`).not.toThrow()
      }
    }
  })
})
