import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createServerEvents } from './use-server-events'

/** WebSocket falso controlable desde el test. */
class FakeSocket {
  static instances: FakeSocket[] = []
  onopen: (() => void) | null = null
  onmessage: ((e: { data: unknown }) => void) | null = null
  onclose: (() => void) | null = null
  onerror: (() => void) | null = null
  closed = false

  constructor(readonly url: string, readonly protocols?: string | string[]) {
    FakeSocket.instances.push(this)
  }

  close() {
    this.closed = true
  }

  open() {
    this.onopen?.()
  }

  message(data: unknown) {
    this.onmessage?.({ data: typeof data === 'string' ? data : JSON.stringify(data) })
  }

  drop() {
    this.onclose?.()
  }
}

const last = () => FakeSocket.instances.at(-1)!

const make = (token: string | null = 'att-token') => createServerEvents({
  baseUrl: 'wss://inventory.example',
  attachmentToken: () => token,
  WebSocket: FakeSocket as unknown as typeof WebSocket,
  throttleMs: 500,
})

beforeEach(() => {
  vi.useFakeTimers()
  FakeSocket.instances = []
})

afterEach(() => {
  vi.useRealTimers()
})

describe('createServerEvents', () => {
  it('connects to the tenant endpoint with the bh-auth subprotocol', () => {
    const ev = make()
    ev.connect('g-1')
    expect(last().url).toBe('wss://inventory.example/api/v1/ws/events?tenant=g-1')
    expect(last().protocols).toEqual(['bh-auth', 'att-token'])
    last().open()
    expect(ev.state.value).toBe('open')
  })

  it('connects without subprotocol when there is no attachments token (cookie auth)', () => {
    const ev = make(null)
    ev.connect('g-1')
    expect(last().protocols).toBeUndefined()
  })

  it('dispatches known topics, ignores pings, garbage and unknown topics', () => {
    const ev = make()
    const onEntity = vi.fn()
    ev.on('entity.mutation', onEntity)
    ev.connect('g-1')
    last().open()

    last().message({ event: 'ping' })
    last().message('not json')
    last().message({ event: 'evil.topic' })
    last().message(new ArrayBuffer(2))
    last().message({ event: 'entity.mutation' })

    expect(onEntity).toHaveBeenCalledTimes(1)
  })

  it('throttles bursts per topic with a trailing delivery', () => {
    const ev = make()
    const onEntity = vi.fn()
    const onTag = vi.fn()
    ev.on('entity.mutation', onEntity)
    ev.on('tag.mutation', onTag)
    ev.connect('g-1')
    last().open()

    for (let i = 0; i < 50; i++) last().message({ event: 'entity.mutation' })
    last().message({ event: 'tag.mutation' })
    expect(onEntity).toHaveBeenCalledTimes(1)
    expect(onTag).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(500)
    expect(onEntity).toHaveBeenCalledTimes(2)
  })

  it('reconnects with exponential backoff from 1 s up to 30 s and resets on open', () => {
    const ev = make()
    ev.connect('g-1')
    const waits: number[] = []
    for (let i = 0; i < 7; i++) {
      const before = FakeSocket.instances.length
      last().drop()
      let waited = 0
      while (FakeSocket.instances.length === before) {
        vi.advanceTimersByTime(1000)
        waited += 1000
      }
      waits.push(waited)
    }
    expect(waits).toEqual([1000, 2000, 4000, 8000, 16000, 30000, 30000])

    last().open()
    const before = FakeSocket.instances.length
    last().drop()
    vi.advanceTimersByTime(1000)
    expect(FakeSocket.instances.length).toBe(before + 1)
  })

  it('switching collection closes the old socket; same collection is a no-op', () => {
    const ev = make()
    ev.connect('g-1')
    const first = last()
    ev.connect('g-1')
    expect(FakeSocket.instances).toHaveLength(1)

    ev.connect('g-2')
    expect(first.closed).toBe(true)
    expect(last().url).toContain('tenant=g-2')
  })

  it('a closed socket does not deliver late events or reconnect after disconnect', () => {
    const ev = make()
    const onEntity = vi.fn()
    ev.on('entity.mutation', onEntity)
    ev.connect('g-1')
    const old = last()
    old.open()
    ev.disconnect()

    old.message({ event: 'entity.mutation' })
    vi.advanceTimersByTime(60_000)

    expect(onEntity).not.toHaveBeenCalled()
    expect(FakeSocket.instances).toHaveLength(1)
    expect(ev.state.value).toBe('idle')
  })

  it('unsubscribe stops delivery and a throwing handler does not block others', () => {
    const ev = make()
    const bad = vi.fn(() => {
      throw new Error('handler bug')
    })
    const good = vi.fn()
    const off = ev.on('tag.mutation', bad)
    ev.on('tag.mutation', good)
    ev.connect('g-1')
    last().open()

    last().message({ event: 'tag.mutation' })
    off()
    vi.advanceTimersByTime(500)
    last().message({ event: 'tag.mutation' })

    expect(bad).toHaveBeenCalledTimes(1)
    expect(good).toHaveBeenCalledTimes(2)
  })
})
