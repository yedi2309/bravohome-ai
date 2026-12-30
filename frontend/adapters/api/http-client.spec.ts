import { describe, expect, it, vi } from 'vitest'
import { ApiError, HttpClient, buildQuery, route } from './http-client'
import { createUserClient } from './user-client'

interface Call { url: string, init: RequestInit }

function fakeFetch(respond: (call: Call) => Response) {
  const calls: Call[] = []
  const fn = vi.fn(async (url: string | URL | Request, init?: RequestInit) => {
    const call = { url: String(url), init: init ?? {} }
    calls.push(call)
    return respond(call)
  })
  return { fn: fn as unknown as typeof fetch, calls }
}

const json = (status: number, body: unknown, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...headers } })

describe('buildQuery / route', () => {
  it('repeats array keys and skips empty values', () => {
    expect(buildQuery({ q: 'drill', tags: ['a', 'b'], page: 2, archived: false, none: undefined, empty: '' }))
      .toBe('?q=drill&tags=a&tags=b&page=2&archived=false')
    expect(buildQuery({})).toBe('')
  })

  it('encodes path parameters (no path traversal)', () => {
    expect(route('/v1/tags/{id}', { id: '../users/self' })).toBe('/v1/tags/..%2Fusers%2Fself')
    expect(() => route('/v1/tags/{id}')).toThrow(/id/)
  })
})

describe('HttpClient', () => {
  it('sends X-Tenant, JSON and same-origin credentials', async () => {
    const f = fakeFetch(() => json(200, { ok: true }))
    const http = new HttpClient({ fetch: f.fn, tenant: () => 'g-1' })

    const res = await http.post('/v1/tags', { name: 'x' })

    expect(res).toEqual({ ok: true })
    const { url, init } = f.calls[0]!
    expect(url).toBe('/api/v1/tags')
    expect(init.method).toBe('POST')
    expect(init.credentials).toBe('same-origin')
    expect(init.body).toBe('{"name":"x"}')
    expect(init.headers).toMatchObject({ 'X-Tenant': 'g-1', 'Content-Type': 'application/json' })
  })

  it('omits X-Tenant without an active collection and never sends Authorization', async () => {
    const f = fakeFetch(() => json(200, []))
    await new HttpClient({ fetch: f.fn, tenant: () => null }).get('/v1/groups/all')
    const headers = f.calls[0]!.init.headers as Record<string, string>
    expect(headers).not.toHaveProperty('X-Tenant')
    expect(headers).not.toHaveProperty('Authorization')
  })

  it('returns undefined for 204', async () => {
    const f = fakeFetch(() => new Response(null, { status: 204 }))
    await expect(new HttpClient({ fetch: f.fn }).delete('/v1/tags/1')).resolves.toBeUndefined()
  })

  it('maps the uniform error body to ApiError', async () => {
    const f = fakeFetch(() => json(422, { error: 'validation failed', fields: { name: 'is required' } }))
    const err = await new HttpClient({ fetch: f.fn }).post('/v1/tags', {}).catch(e => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 422, message: 'validation failed', fields: { name: 'is required' }, fromBackend: true })
  })

  it('marks errors that do not come from BravoHome (a proxy in front)', async () => {
    const f = fakeFetch(() => new Response('<html>Sign in to GitHub</html>', { status: 401, statusText: 'Unauthorized' }))
    const err = await new HttpClient({ fetch: f.fn }).post('/v1/users/login', {}, { silent: true }).catch(e => e)
    expect(err).toMatchObject({ status: 401, fromBackend: false })
    const other = fakeFetch(() => json(401, { message: 'not ours' }))
    const err2 = await new HttpClient({ fetch: other.fn }).post('/v1/users/login', {}, { silent: true }).catch(e => e)
    expect(err2).toMatchObject({ status: 401, fromBackend: false })
  })

  it('exposes Retry-After on 429', async () => {
    const f = fakeFetch(() => json(429, { error: 'too many requests' }, { 'Retry-After': '30' }))
    const err = await new HttpClient({ fetch: f.fn }).post('/v1/users/login', {}, { silent: true }).catch(e => e)
    expect(err).toMatchObject({ status: 429, retryAfter: 30 })
  })

  it('runs the global 401 and 403 interceptors unless silent', async () => {
    const onUnauthorized = vi.fn()
    const onForbidden = vi.fn()
    let status = 401
    const f = fakeFetch(() => json(status, { error: 'x' }))
    const http = new HttpClient({ fetch: f.fn, onUnauthorized, onForbidden })

    await http.get('/v1/users/self').catch(() => undefined)
    await http.get('/v1/users/self', { silent: true }).catch(() => undefined)
    status = 403
    await http.get('/v1/tags').catch(() => undefined)

    expect(onUnauthorized).toHaveBeenCalledTimes(1)
    expect(onUnauthorized).toHaveBeenCalledWith('/v1/users/self')
    expect(onForbidden).toHaveBeenCalledTimes(1)
  })

  it('reports network failures as status 0', async () => {
    const http = new HttpClient({ fetch: (async () => { throw new TypeError('Failed to fetch') }) as typeof fetch })
    const err = await http.get('/v1/status').catch(e => e)
    expect(err).toBeInstanceOf(ApiError)
    expect((err as ApiError).isNetwork).toBe(true)
  })

  it('tolerates non-JSON error bodies', async () => {
    const f = fakeFetch(() => new Response('<html>bad gateway</html>', { status: 502, statusText: 'Bad Gateway' }))
    const err = await new HttpClient({ fetch: f.fn }).get('/v1/status').catch(e => e)
    expect(err).toMatchObject({ status: 502, message: 'Bad Gateway' })
  })

  it('sends multipart forms without forcing a Content-Type', async () => {
    const f = fakeFetch(() => json(201, { id: 'a1' }))
    const client = createUserClient(new HttpClient({ fetch: f.fn }))

    await client.items.uploadAttachment('e1', new Blob(['x']), { type: 'photo', primary: true })

    const { url, init } = f.calls[0]!
    expect(url).toBe('/api/v1/entities/e1/attachments')
    expect(init.body).toBeInstanceOf(FormData)
    expect((init.headers as Record<string, string>)['Content-Type']).toBeUndefined()
    const form = init.body as FormData
    expect(form.get('type')).toBe('photo')
    expect(form.get('primary')).toBe('true')
  })
})

describe('UserClient', () => {
  it('exposes the 16 client classes of useUserApi()', () => {
    const client = createUserClient(new HttpClient())
    const names = Object.keys(client).filter(k => k !== 'http').sort()
    expect(names).toEqual([
      'actions', 'assets', 'backups', 'entityTypes', 'group', 'items', 'labelTemplates', 'locationIcons',
      'maintenance', 'notifiers', 'products', 'reports', 'stats', 'tags', 'templates', 'user',
    ])
  })

  it('builds attachment URLs with the attachments token for <img src>', () => {
    const client = createUserClient(new HttpClient())
    expect(client.items.attachmentUrl('e1', 'a1', 'tok')).toBe('/api/v1/entities/e1/attachments/a1?access_token=tok')
  })

  it('adds the active collection as ?tenant to <img src> URLs (no X-Tenant header there)', () => {
    const client = createUserClient(new HttpClient({ tenant: () => 'g-2' }))
    expect(client.items.attachmentUrl('e1', 'a1')).toBe('/api/v1/entities/e1/attachments/a1?tenant=g-2')
    expect(client.items.attachmentUrl('e1', 'a1', 'tok')).toBe('/api/v1/entities/e1/attachments/a1?access_token=tok&tenant=g-2')
  })

  it('does not add ?tenant to fetch requests, which carry X-Tenant', async () => {
    const f = fakeFetch(() => json(200, []))
    await new HttpClient({ fetch: f.fn, tenant: () => 'g-1' }).get('/v1/tags')
    expect(f.calls[0]!.url).toBe('/api/v1/tags')
  })

  it('serializes entity search filters', async () => {
    const f = fakeFetch(() => json(200, { items: [], page: 1, pageSize: 24, total: 0, totalPrice: 0 }))
    const client = createUserClient(new HttpClient({ fetch: f.fn }))
    await client.items.list({ q: 'drill', tags: ['t1', 't2'], includeArchived: true, orderBy: 'name' })
    expect(f.calls[0]!.url).toBe('/api/v1/entities?q=drill&tags=t1&tags=t2&includeArchived=true&orderBy=name')
  })
})
