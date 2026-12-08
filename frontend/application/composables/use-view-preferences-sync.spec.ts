import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { PREFERENCES_STORAGE_KEY, defaultPreferences, toSynced } from '../../domain/preferences'
import { FakeEvents, FakeSettings, FakeStorage } from '../testing/fakes'
import { PREFERENCES_BASE_KEY, createPreferencesSync } from './use-view-preferences-sync'

let settings: FakeSettings
let storage: FakeStorage
let events: FakeEvents

const make = (onConflict?: (f: string[]) => void) => createPreferencesSync({ settings, storage, events, onConflict })
const synced = (patch: Record<string, unknown> = {}) => ({ ...toSynced(defaultPreferences()), ...patch })

beforeEach(() => {
  vi.useFakeTimers()
  settings = new FakeSettings()
  storage = new FakeStorage()
  events = new FakeEvents()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('createPreferencesSync', () => {
  it('reads sanitized local preferences before any network call', () => {
    storage.set(PREFERENCES_STORAGE_KEY, JSON.stringify({ theme: 'night', itemsPerTablePage: 7 }))

    const sync = make()

    expect(sync.prefs.value.theme).toBe('night')
    expect(sync.prefs.value.itemsPerTablePage).toBe(24)
    expect(settings.loads).toBe(0)
  })

  it('uploads local preferences when the server has none (new user)', async () => {
    storage.set(PREFERENCES_STORAGE_KEY, JSON.stringify({ theme: 'dracula' }))
    const sync = make()

    await sync.start()
    await vi.runAllTimersAsync()

    expect(settings.saves).toHaveLength(1)
    expect(settings.saves[0]).toMatchObject({ theme: 'dracula' })
    expect(settings.saves[0]).not.toHaveProperty('itemDisplayView')
  })

  it('lets the server win on a device without sync history', async () => {
    settings.remote = synced({ theme: 'glassdark', itemsPerTablePage: 96 })
    const sync = make()

    await sync.start()
    await vi.runAllTimersAsync()

    expect(sync.prefs.value.theme).toBe('glassdark')
    expect(sync.prefs.value.itemsPerTablePage).toBe(96)
    expect(settings.saves).toHaveLength(0)
    expect(JSON.parse(storage.get(PREFERENCES_BASE_KEY)!)).toMatchObject({ theme: 'glassdark' })
  })

  it('debounces local edits (400 ms) into a single upload', async () => {
    settings.remote = synced()
    const sync = make()
    await sync.start()

    sync.prefs.value.theme = 'night'
    await vi.advanceTimersByTimeAsync(200)
    sync.prefs.value.itemsPerTablePage = 48
    await vi.advanceTimersByTimeAsync(399)
    expect(settings.saves).toHaveLength(0)
    await vi.advanceTimersByTimeAsync(1)

    expect(settings.saves).toEqual([synced({ theme: 'night', itemsPerTablePage: 48 })])
    expect(sync.dirty.value).toBe(false)
    expect(JSON.parse(storage.get(PREFERENCES_STORAGE_KEY)!).theme).toBe('night')
  })

  it('persists nested edits too', async () => {
    settings.remote = synced()
    const sync = make()
    await sync.start()

    sync.prefs.value.duplicate.copyPrefix = 'Dup: '
    await vi.advanceTimersByTimeAsync(400)

    expect(settings.saves[0]).toMatchObject({ duplicate: { copyPrefix: 'Dup: ' } })
  })

  it('does not upload device-local fields', async () => {
    settings.remote = synced()
    const sync = make()
    await sync.start()

    sync.prefs.value.itemDisplayView = 'table'
    sync.prefs.value.shownMultiTabWarning = true
    await vi.advanceTimersByTimeAsync(1000)

    expect(settings.saves).toHaveLength(0)
    expect(JSON.parse(storage.get(PREFERENCES_STORAGE_KEY)!).itemDisplayView).toBe('table')
  })

  it('retries a failed upload every second', async () => {
    settings.remote = synced()
    const sync = make()
    await sync.start()
    settings.failSaves = 2

    sync.prefs.value.theme = 'coffee'
    await vi.advanceTimersByTimeAsync(400)
    expect(settings.saves).toHaveLength(0)
    await vi.advanceTimersByTimeAsync(1000)
    expect(settings.saves).toHaveLength(0)
    await vi.advanceTimersByTimeAsync(1000)

    expect(settings.saves).toEqual([synced({ theme: 'coffee' })])
  })

  it('reloads on user.mutation and keeps device-local fields', async () => {
    settings.remote = synced()
    const sync = make()
    await sync.start()
    sync.prefs.value.itemDisplayView = 'table'

    settings.remote = { ...synced({ theme: 'winter' }), itemDisplayView: 'card' }
    events.emit('user.mutation')
    await vi.runAllTimersAsync()

    expect(sync.prefs.value.theme).toBe('winter')
    expect(sync.prefs.value.itemDisplayView).toBe('table')
    expect(settings.saves).toHaveLength(0)
  })

  it('merges concurrent edits field by field and uploads the result', async () => {
    settings.remote = synced()
    const sync = make()
    await sync.start()

    // Edición local aún sin subir y edición de otro dispositivo en otro campo.
    sync.prefs.value.itemsPerTablePage = 96
    settings.remote = synced({ theme: 'night' })
    await sync.pull()
    await vi.runAllTimersAsync()

    expect(sync.prefs.value.theme).toBe('night')
    expect(sync.prefs.value.itemsPerTablePage).toBe(96)
    expect(settings.remote).toEqual(synced({ theme: 'night', itemsPerTablePage: 96 }))
  })

  it('resolves a true conflict in favour of this device and reports it', async () => {
    settings.remote = synced()
    const conflicts = vi.fn()
    const sync = make(conflicts)
    await sync.start()

    sync.prefs.value.theme = 'night'
    settings.remote = synced({ theme: 'dracula' })
    await sync.pull()
    await vi.runAllTimersAsync()

    expect(sync.prefs.value.theme).toBe('night')
    expect(conflicts).toHaveBeenCalledWith(['theme'])
    expect(settings.remote).toMatchObject({ theme: 'night' })
  })

  it('discards a read that overlapped its own upload (revision control)', async () => {
    settings.remote = synced()
    const sync = make()
    await sync.start()

    // Lectura lenta que empieza antes de que se suba el cambio propio.
    let release!: () => void
    settings.gate = new Promise<void>((r) => {
      release = r
    })
    const pulling = sync.pull()
    sync.prefs.value.theme = 'night'
    await vi.advanceTimersByTimeAsync(400) // se sube 'night'
    settings.gate = null
    release() // la lectura antigua (bravohome) llega tarde
    await pulling
    await vi.runAllTimersAsync()

    expect(sync.prefs.value.theme).toBe('night')
    expect(settings.remote).toMatchObject({ theme: 'night' })
  })

  it('keeps offline edits across a reload thanks to the persisted base', async () => {
    settings.remote = synced()
    const first = make()
    await first.start()
    first.stop()
    // Edición offline guardada solo en localStorage.
    storage.set(PREFERENCES_STORAGE_KEY, JSON.stringify({ ...defaultPreferences(), itemsPerTablePage: 12 }))

    const second = make()
    await second.start()
    await vi.runAllTimersAsync()

    expect(second.prefs.value.itemsPerTablePage).toBe(12)
    expect(settings.remote).toMatchObject({ itemsPerTablePage: 12 })
  })

  it('adopts changes written by another tab without uploading them again', async () => {
    settings.remote = synced()
    const sync = make()
    await sync.start()

    storage.set(PREFERENCES_BASE_KEY, JSON.stringify(synced({ theme: 'aqua' })))
    storage.externalWrite(PREFERENCES_STORAGE_KEY, JSON.stringify({ ...defaultPreferences(), theme: 'aqua' }))
    await vi.runAllTimersAsync()

    expect(sync.prefs.value.theme).toBe('aqua')
    expect(settings.saves).toHaveLength(0)
  })

  it('flush uploads pending edits immediately', async () => {
    settings.remote = synced()
    const sync = make()
    await sync.start()

    sync.prefs.value.theme = 'lofi'
    await sync.flush()

    expect(settings.saves).toEqual([synced({ theme: 'lofi' })])
  })

  it('stop unsubscribes and cancels pending uploads', async () => {
    settings.remote = synced()
    const sync = make()
    await sync.start()

    sync.prefs.value.theme = 'lofi'
    sync.stop()
    await vi.advanceTimersByTimeAsync(2000)

    expect(settings.saves).toHaveLength(0)
    expect(events.count('user.mutation')).toBe(0)
  })
})
