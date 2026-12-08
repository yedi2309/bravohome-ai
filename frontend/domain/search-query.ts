import { PAGE_SIZES, type PageSize } from './preferences'

/**
 * Estado de /search sincronizado con la URL (sección 5.2): 14 parámetros de
 * consulta. Las funciones son puras: la página traduce `route.query` con
 * `parseSearchQuery` y escribe con `toSearchQuery`, que omite los valores por
 * defecto para que la URL quede corta y compartible.
 */
export const ORDER_FIELDS = ['name', 'createdAt', 'updatedAt', 'assetId'] as const
export type OrderField = (typeof ORDER_FIELDS)[number]

export interface SearchState {
  q: string
  page: number
  pageSize: PageSize
  tags: string[]
  matchAllTags: boolean
  negateTags: boolean
  locations: string[]
  types: string[]
  onlyWithPhoto: boolean
  onlyWithoutPhoto: boolean
  archived: boolean
  /** Campos personalizados "nombre=valor". */
  fields: string[]
  orderBy: OrderField
  orderDirection: 'asc' | 'desc'
}

/** Los 14 parámetros de URL, en el orden en que se escriben. */
export const SEARCH_PARAMS = [
  'q', 'page', 'pageSize', 'tags', 'matchAllTags', 'negateTags', 'locations', 'types',
  'onlyWithPhoto', 'onlyWithoutPhoto', 'archived', 'fields', 'orderBy', 'orderDirection',
] as const satisfies readonly (keyof SearchState)[]

export function defaultSearchState(pageSize: PageSize = 24): SearchState {
  return {
    q: '', page: 1, pageSize, tags: [], matchAllTags: false, negateTags: false, locations: [], types: [],
    onlyWithPhoto: false, onlyWithoutPhoto: false, archived: false, fields: [], orderBy: 'name', orderDirection: 'asc',
  }
}

type RawQuery = Record<string, string | null | undefined | (string | null)[]>

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const MAX_LIST = 50

function first(v: RawQuery[string]): string | undefined {
  if (Array.isArray(v)) return v.find((s): s is string => typeof s === 'string')
  return v ?? undefined
}

function list(v: RawQuery[string], valid: (s: string) => boolean): string[] {
  const raw = Array.isArray(v) ? v : v == null ? [] : [v]
  const out: string[] = []
  for (const s of raw) {
    if (typeof s !== 'string') continue
    // También admite valores separados por comas (enlaces escritos a mano).
    for (const part of s.split(',')) {
      const p = part.trim()
      if (p !== '' && valid(p) && !out.includes(p)) out.push(p)
    }
  }
  return out.slice(0, MAX_LIST)
}

const flag = (v: RawQuery[string]) => first(v) === 'true' || first(v) === '1'
const isUuid = (s: string) => UUID.test(s)
const isField = (s: string) => s.includes('=') && s.length <= 200 && !s.startsWith('=')

/** Lee el estado de la URL. Cualquier valor inválido toma su valor por defecto. */
export function parseSearchQuery(query: RawQuery, defaultPageSize: PageSize = 24): SearchState {
  const d = defaultSearchState(defaultPageSize)
  const page = Number(first(query.page))
  const size = Number(first(query.pageSize))
  const order = first(query.orderBy)
  return {
    q: (first(query.q) ?? '').slice(0, 500),
    page: Number.isSafeInteger(page) && page >= 1 ? page : 1,
    pageSize: PAGE_SIZES.includes(size as PageSize) ? size as PageSize : d.pageSize,
    tags: list(query.tags, isUuid),
    matchAllTags: flag(query.matchAllTags),
    negateTags: flag(query.negateTags),
    locations: list(query.locations, isUuid),
    types: list(query.types, isUuid),
    onlyWithPhoto: flag(query.onlyWithPhoto),
    onlyWithoutPhoto: flag(query.onlyWithoutPhoto) && !flag(query.onlyWithPhoto),
    archived: flag(query.archived),
    fields: list(query.fields, isField),
    orderBy: ORDER_FIELDS.includes(order as OrderField) ? order as OrderField : d.orderBy,
    orderDirection: first(query.orderDirection) === 'desc' ? 'desc' : 'asc',
  }
}

/** Escribe el estado como query de URL, sin los valores por defecto. */
export function toSearchQuery(s: SearchState, defaultPageSize: PageSize = 24): Record<string, string | string[]> {
  const d = defaultSearchState(defaultPageSize)
  const out: Record<string, string | string[]> = {}
  for (const key of SEARCH_PARAMS) {
    const v = s[key]
    const dv = d[key]
    if (Array.isArray(v)) {
      if (v.length > 0) out[key] = [...v]
    }
    else if (v !== dv && v !== '') {
      out[key] = String(v)
    }
  }
  return out
}

/** Parámetros de GET /v1/entities equivalentes al estado. */
export function toEntityQuery(s: SearchState) {
  return {
    q: s.q.trim() || undefined,
    page: s.page,
    pageSize: s.pageSize,
    tags: s.tags,
    matchAllTags: s.matchAllTags || undefined,
    negateTags: s.negateTags || undefined,
    parentIds: s.locations,
    entityTypeIds: s.types,
    onlyWithPhoto: s.onlyWithPhoto || undefined,
    onlyWithoutPhoto: s.onlyWithoutPhoto || undefined,
    includeArchived: s.archived || undefined,
    fields: s.fields,
    orderBy: s.orderBy,
    orderDirection: s.orderDirection,
  }
}

/** Número de filtros activos (insignia del botón "Filtros"). */
export function activeFilterCount(s: SearchState): number {
  return [
    s.tags.length > 0, s.locations.length > 0, s.types.length > 0, s.onlyWithPhoto, s.onlyWithoutPhoto,
    s.archived, s.fields.length > 0,
  ].filter(Boolean).length
}

/**
 * El fragmento `#000-001` (o `#1`) de /search es un salto directo por Asset
 * ID. Devuelve el texto de búsqueda equivalente o `null`.
 */
export function assetIdFromHash(hash: string): string | null {
  const h = decodeURIComponent(hash.replace(/^#/, '')).trim()
  return /^\d{1,15}(?:-\d{3})?$/.test(h) ? `#${h}` : null
}
