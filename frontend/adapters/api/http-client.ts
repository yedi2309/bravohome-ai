import type { ErrorBody } from './types/data-contracts'

/**
 * Cliente HTTP de /api. Es el único punto de la SPA que llama a `fetch`
 * (ui/ nunca lo hace) y el que aplica las reglas de la sección 5.3:
 *
 *  - Cabecera `X-Tenant` con la colección activa.
 *  - Autenticación por cookie HttpOnly (`credentials: 'same-origin'`): la SPA
 *    nunca lee ni guarda el token de sesión.
 *  - Interceptores globales: 401 invalida la sesión y 403 descarta la
 *    colección activa.
 *  - Errores con el formato uniforme del backend (`ApiError`).
 */
export type QueryValue = string | number | boolean | null | undefined | readonly (string | number | boolean)[]
export type Query = Record<string, QueryValue>

export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
    readonly fields: Record<string, string> = {},
    readonly retryAfter: number | null = null,
    /**
     * true si la respuesta trae el cuerpo de error uniforme de BravoHome. Un
     * error sin él viene de algo que está delante (un proxy como el de los
     * puertos privados de Codespaces), no de la aplicación.
     */
    readonly fromBackend = false,
  ) {
    super(message)
    this.name = 'ApiError'
  }

  /** Error de red o respuesta no JSON (status 0 si no hubo respuesta). */
  get isNetwork(): boolean {
    return this.status === 0
  }
}

export interface HttpClientOptions {
  /** Prefijo de la API; '/api' en producción y con el proxy de desarrollo. */
  baseUrl?: string
  /** Colección activa para `X-Tenant`; `null` no envía la cabecera. */
  tenant?: () => string | null
  onUnauthorized?: (path: string) => void
  onForbidden?: (path: string) => void
  fetch?: typeof fetch
}

export interface RequestOptions {
  query?: Query
  signal?: AbortSignal
  /** No dispara los interceptores 401/403 (p. ej. login o /users/self inicial). */
  silent?: boolean
  headers?: Record<string, string>
}

/** Serializa la query con claves repetidas (`tags=a&tags=b`), como lee el backend. */
export function buildQuery(query: Query | undefined): string {
  if (!query) return ''
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(query)) {
    if (v === undefined || v === null || v === '') continue
    if (Array.isArray(v)) for (const e of v) p.append(k, String(e))
    else p.append(k, String(v))
  }
  const s = p.toString()
  return s === '' ? '' : `?${s}`
}

/** Sustituye `{name}` por el parámetro codificado. */
export function route(template: string, params: Record<string, string | number> = {}): string {
  return template.replace(/\{(\w+)\}/g, (_, name: string) => {
    const v = params[name]
    if (v === undefined || v === '') throw new Error(`missing path parameter ${name}`)
    return encodeURIComponent(String(v))
  })
}

export class HttpClient {
  private readonly baseUrl: string
  private readonly opts: HttpClientOptions

  constructor(opts: HttpClientOptions = {}) {
    this.opts = opts
    this.baseUrl = (opts.baseUrl ?? '/api').replace(/\/$/, '')
  }

  /**
   * URL absoluta en el origen para `<img src>` o enlaces de descarga. El
   * navegador no envía `X-Tenant` en esas peticiones, así que la colección
   * activa viaja como `?tenant` (mwTenant la acepta); sin ella, el backend
   * usaría la colección por defecto y respondería 404 en las demás.
   */
  url(path: string, query?: Query): string {
    const tenant = this.opts.tenant?.()
    return this.endpoint(path, tenant ? { ...query, tenant } : query)
  }

  private endpoint(path: string, query?: Query): string {
    return `${this.baseUrl}${path}${buildQuery(query)}`
  }

  get<T>(path: string, o?: RequestOptions): Promise<T> {
    return this.json<T>('GET', path, undefined, o)
  }

  post<T = void>(path: string, body?: unknown, o?: RequestOptions): Promise<T> {
    return this.json<T>('POST', path, body, o)
  }

  put<T = void>(path: string, body?: unknown, o?: RequestOptions): Promise<T> {
    return this.json<T>('PUT', path, body, o)
  }

  patch<T = void>(path: string, body?: unknown, o?: RequestOptions): Promise<T> {
    return this.json<T>('PATCH', path, body, o)
  }

  delete(path: string, o?: RequestOptions): Promise<undefined> {
    return this.json<undefined>('DELETE', path, undefined, o)
  }

  /** POST multipart: el navegador fija el boundary del Content-Type. */
  form<T>(path: string, form: FormData, o?: RequestOptions): Promise<T> {
    return this.send('POST', path, form, o).then(r => this.parse<T>(r))
  }

  /** Respuesta binaria (CSV, ZIP, PNG, PDF). */
  async blob(method: 'GET' | 'POST', path: string, body?: unknown, o?: RequestOptions): Promise<Blob> {
    const res = await this.send(method, path, body === undefined ? undefined : JSON.stringify(body), o, body !== undefined)
    return res.blob()
  }

  private async json<T>(method: string, path: string, body: unknown, o?: RequestOptions): Promise<T> {
    const res = await this.send(method, path, body === undefined ? undefined : JSON.stringify(body), o, body !== undefined)
    return this.parse<T>(res)
  }

  private async parse<T>(res: Response): Promise<T> {
    if (res.status === 204 || res.headers.get('Content-Length') === '0') return undefined as T
    const type = res.headers.get('Content-Type') ?? ''
    if (!type.includes('application/json')) return undefined as T
    return await res.json() as T
  }

  private async send(method: string, path: string, body: BodyInit | undefined, o: RequestOptions = {}, isJson = false): Promise<Response> {
    const headers: Record<string, string> = { Accept: 'application/json', ...o.headers }
    if (isJson) headers['Content-Type'] = 'application/json'
    const tenant = this.opts.tenant?.()
    if (tenant) headers['X-Tenant'] = tenant
    const doFetch = this.opts.fetch ?? globalThis.fetch.bind(globalThis)
    let res: Response
    try {
      res = await doFetch(this.endpoint(path, o.query), {
        method, headers, body, signal: o.signal, credentials: 'same-origin', cache: 'no-store',
      })
    }
    catch (err) {
      if ((err as Error).name === 'AbortError') throw err
      throw new ApiError(0, 'network error')
    }
    if (res.ok) return res
    const error = await readError(res)
    if (!o.silent) {
      if (res.status === 401) this.opts.onUnauthorized?.(path)
      else if (res.status === 403) this.opts.onForbidden?.(path)
    }
    throw error
  }
}

async function readError(res: Response): Promise<ApiError> {
  const retry = Number(res.headers.get('Retry-After'))
  const retryAfter = Number.isFinite(retry) && retry > 0 ? retry : null
  try {
    const body = await res.json() as Partial<ErrorBody>
    const uniform = typeof body.error === 'string'
    const message = uniform ? body.error! : res.statusText
    return new ApiError(res.status, message, body.fields ?? {}, retryAfter, uniform)
  }
  catch {
    return new ApiError(res.status, res.statusText || `HTTP ${res.status}`, {}, retryAfter)
  }
}
