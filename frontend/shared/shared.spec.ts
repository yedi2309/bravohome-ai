import { afterEach, describe, expect, it, vi } from 'vitest'
import { dedupe, throttle } from './dedupe'
import { jsonClone, jsonEqual } from './equal'
import { resolveLocale } from './locale'

describe('jsonEqual', () => {
  it.each([
    [{ a: 1, b: [1, { c: 2 }] }, { b: [1, { c: 2 }], a: 1 }, true],
    [{ a: 1 }, { a: 1, b: undefined }, true],
    [[1, 2], [2, 1], false],
    [{ a: null }, { a: undefined }, false],
    [[], {}, false],
    ['1', 1, false],
  ])('%j vs %j -> %s', (a, b, want) => {
    expect(jsonEqual(a, b)).toBe(want)
  })

  it('jsonClone makes an independent deep copy', () => {
    const src = { a: { b: [1] } }
    const copy = jsonClone(src)
    copy.a.b.push(2)
    expect(src.a.b).toEqual([1])
  })
})

describe('dedupe', () => {
  it('shares the in-flight promise and allows a new call afterwards', async () => {
    let calls = 0
    let release!: (v: number) => void
    const fn = dedupe(() => {
      calls++
      return new Promise<number>((r) => {
        release = r
      })
    })
    const a = fn()
    const b = fn()
    expect(a).toBe(b)
    release(1)
    await expect(a).resolves.toBe(1)
    void fn()
    expect(calls).toBe(2)
  })

  it('clears the in-flight promise on failure', async () => {
    let fail = true
    const fn = dedupe(async () => {
      if (fail) throw new Error('boom')
      return 'ok'
    })
    await expect(fn()).rejects.toThrow('boom')
    fail = false
    await expect(fn()).resolves.toBe('ok')
  })
})

describe('throttle', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('runs immediately, then at most once per interval with a trailing call', () => {
    vi.useFakeTimers()
    const spy = vi.fn()
    const t = throttle(spy, 500)
    t()
    t()
    t()
    expect(spy).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(499)
    expect(spy).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(1)
    expect(spy).toHaveBeenCalledTimes(2)
    vi.advanceTimersByTime(2000)
    expect(spy).toHaveBeenCalledTimes(2)
  })

  it('cancel drops the pending trailing call', () => {
    vi.useFakeTimers()
    const spy = vi.fn()
    const t = throttle(spy, 500)
    t()
    t()
    t.cancel()
    vi.advanceTimersByTime(1000)
    expect(spy).toHaveBeenCalledTimes(1)
  })
})

describe('resolveLocale', () => {
  const supported = ['es', 'en', 'pt-BR']

  it.each([
    ['es', [], 'es'],
    [null, ['es-MX', 'en'], 'es'],
    [null, ['pt_br'], 'pt-BR'],
    [null, ['pt-PT'], 'pt-BR'],
    ['fr', ['de'], 'en'],
    [null, [], 'en'],
  ] as const)('preferred=%s browser=%j -> %s', (pref, browser, want) => {
    expect(resolveLocale(pref, browser, supported, 'en')).toBe(want)
  })
})
