import { describe, expect, it, vi } from 'vitest'
import es from '../locales/es.json'
import en from '../locales/en.json'
import { clearSessionFlag, hasSession, readCookie } from './browser/cookies'
import { createLocalStorage, createMemoryStorage } from './browser/local-storage'
import { applyTheme } from './browser/theme-dom'
import { toTreeNode } from './gateways'
import { createAppI18n } from './i18n/create-i18n'

describe('i18n (ICU MessageFormat)', () => {
  it('formats plurals, select and interpolation per locale', () => {
    const i18n = createAppI18n('es')
    const t = i18n.global.t
    expect(t('inventory.items', { count: 0 })).toBe('Sin artículos')
    expect(t('inventory.items', { count: 1 })).toBe('1 artículo')
    expect(t('inventory.items', { count: 1234 })).toBe('1234 artículos')
    expect(t('status.registration', { allowed: 'true' })).toBe('Registro abierto')
    expect(t('theme.current', { name: 'Dracula' })).toBe('Tema actual: Dracula')

    i18n.global.locale.value = 'en'
    expect(t('inventory.items', { count: 2 })).toBe('2 items')
  })

  it('es and en define exactly the same keys', () => {
    const keys = (o: object, p = ''): string[] => Object.entries(o).flatMap(([k, v]) =>
      typeof v === 'object' ? keys(v as object, `${p}${k}.`) : [`${p}${k}`])
    expect(keys(es).sort()).toEqual(keys(en).sort())
  })
})

describe('cookies', () => {
  it('reads the readable session flag only', () => {
    const jar = 'bh.auth.session=true; bh.auth.attachment_token=abc%3D; other=1'
    expect(hasSession(jar)).toBe(true)
    expect(readCookie('bh.auth.attachment_token', jar)).toBe('abc=')
    expect(hasSession('bh.auth.session=false')).toBe(false)
    expect(readCookie('missing', jar)).toBeNull()
  })

  it('expires the session flag', () => {
    const doc = { cookie: '' }
    clearSessionFlag(doc)
    expect(doc.cookie).toMatch(/^bh\.auth\.session=; Max-Age=0; Path=\//)
  })
})

describe('local storage adapter', () => {
  it('survives a storage that throws (private mode, quota)', () => {
    const broken = {
      getItem: () => { throw new Error('denied') },
      setItem: () => { throw new Error('quota') },
      removeItem: () => { throw new Error('denied') },
    } as unknown as Storage
    const s = createLocalStorage(broken, undefined)
    expect(s.get('k')).toBeNull()
    expect(() => s.set('k', 'v')).not.toThrow()
    expect(() => s.remove('k')).not.toThrow()
  })

  it('notifies changes from other tabs for the watched key', () => {
    const target = new EventTarget()
    const s = createLocalStorage(createMemoryStorageAsStorage(), target)
    const spy = vi.fn()
    const off = s.watch!('prefs', spy)
    target.dispatchEvent(Object.assign(new Event('storage'), { key: 'other', newValue: 'x' }))
    target.dispatchEvent(Object.assign(new Event('storage'), { key: 'prefs', newValue: 'y' }))
    off()
    target.dispatchEvent(Object.assign(new Event('storage'), { key: 'prefs', newValue: 'z' }))
    expect(spy).toHaveBeenCalledTimes(1)
    expect(spy).toHaveBeenCalledWith('y')
  })
})

function createMemoryStorageAsStorage(): Storage {
  const m = createMemoryStorage()
  return { getItem: m.get, setItem: m.set, removeItem: m.remove } as unknown as Storage
}

describe('applyTheme', () => {
  it('sets data-theme, the dark class and color-scheme', () => {
    const classes = new Set<string>()
    const root = {
      dataset: {} as Record<string, string>,
      style: {} as Record<string, string>,
      classList: { toggle: (c: string, on: boolean) => (on ? classes.add(c) : classes.delete(c)) },
    }
    applyTheme('bravohome', root as unknown as HTMLElement)
    expect(root.dataset.theme).toBe('bravohome')
    expect(classes.has('dark')).toBe(false)
    expect(root.style.colorScheme).toBe('light')
    // Un tema desconocido vuelve al predeterminado, Dark Glass.
    applyTheme('unknown-theme', root as unknown as HTMLElement)
    expect(root.dataset.theme).toBe('glassdark')
    expect(classes.has('dark')).toBe(true)
    expect(root.style.colorScheme).toBe('dark')
  })
})

describe('gateways', () => {
  it('maps the tree contract recursively and tolerates null children', () => {
    const node = toTreeNode({
      id: 'a', name: 'A', icon: '', isLocation: true,
      children: [{ id: 'b', name: 'B', icon: '', isLocation: false, children: null as never }],
    })
    expect(node.children[0]).toEqual({ id: 'b', name: 'B', icon: '', isLocation: false, children: [] })
  })
})
