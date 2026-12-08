import { isPlainObject, jsonClone, jsonEqual } from '../shared/equal'
import { DEFAULT_THEME, isTheme } from './themes'

/**
 * Preferencias de vista del usuario (sección 5.3). Se guardan en
 * localStorage["bravohome/preferences/location"] y se sincronizan con
 * /v1/users/self/settings mediante una fusión a tres bandas campo a campo.
 */
export const PREFERENCES_STORAGE_KEY = 'bravohome/preferences/location'

export const PAGE_SIZES = [12, 24, 48, 96] as const
export type PageSize = (typeof PAGE_SIZES)[number]

export interface DuplicateSettings {
  copyMaintenance: boolean
  copyAttachments: boolean
  copyCustomFields: boolean
  copyPrefix: string
}

export interface PrinterSettings {
  /** Ancho de cinta en mm (Supvan T50M Pro). */
  tapeWidthMm: 6 | 9 | 12 | 15 | 20 | 24 | 30 | 40 | 50
  /** Alto en mm; 0 = proporcional automático. */
  heightMm: number
  density: 1 | 2 | 3 | 4 | 5
  autoCut: boolean
}

/** Búsqueda guardada de /search: nombre y query de URL serializada. */
export interface SavedSearch {
  name: string
  query: string
}

export const MAX_SAVED_SEARCHES = 20

export interface ViewPreferences {
  theme: string
  collectionId: string | null
  itemDisplayView: 'card' | 'table'
  shownMultiTabWarning: boolean
  language: string | null
  overrideFormatLocale: string | null
  itemsPerTablePage: PageSize
  tableHiddenColumns: string[]
  tableColumnOrder: string[]
  showLocationItems: boolean
  duplicate: DuplicateSettings
  printer: PrinterSettings
  savedSearches: SavedSearch[]
}

/** Campos propios del dispositivo: ni se envían ni se reciben del servidor. */
export const DEVICE_LOCAL_KEYS = ['itemDisplayView', 'shownMultiTabWarning'] as const satisfies readonly (keyof ViewPreferences)[]

export const TAPE_WIDTHS = [6, 9, 12, 15, 20, 24, 30, 40, 50] as const

export function defaultPreferences(): ViewPreferences {
  return {
    theme: DEFAULT_THEME,
    collectionId: null,
    itemDisplayView: 'card',
    shownMultiTabWarning: false,
    language: null,
    overrideFormatLocale: null,
    itemsPerTablePage: 24,
    tableHiddenColumns: [],
    tableColumnOrder: [],
    showLocationItems: true,
    duplicate: { copyMaintenance: false, copyAttachments: true, copyCustomFields: true, copyPrefix: 'Copy of ' },
    printer: { tapeWidthMm: 12, heightMm: 0, density: 3, autoCut: true },
    savedSearches: [],
  }
}

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const LOCALE = /^[a-z]{2,3}(?:[-_][A-Za-z0-9]{2,8})*$/

const str = (v: unknown, max = 200): v is string => typeof v === 'string' && v.length <= max
const bool = (v: unknown): v is boolean => typeof v === 'boolean'
const savedList = (v: unknown): SavedSearch[] | null => {
  if (!Array.isArray(v)) return null
  return v.filter((x): x is SavedSearch => isPlainObject(x) && str(x.name, 60) && x.name.trim() !== '' && str(x.query, 2000))
    .slice(0, MAX_SAVED_SEARCHES).map(x => ({ name: x.name, query: x.query }))
}
const strList = (v: unknown): v is string[] => Array.isArray(v) && v.length <= 100 && v.every(s => str(s, 100))

/**
 * Convierte un valor desconocido (localStorage, servidor) en preferencias
 * válidas: cada campo inválido o ausente toma su valor por defecto. Nunca
 * lanza: el almacenamiento puede estar manipulado o venir de otra versión.
 */
export function sanitizePreferences(input: unknown): ViewPreferences {
  const d = defaultPreferences()
  if (!isPlainObject(input)) return d
  const v = input
  const dup = isPlainObject(v.duplicate) ? v.duplicate : {}
  const pr = isPlainObject(v.printer) ? v.printer : {}
  return {
    theme: isTheme(v.theme) ? v.theme : d.theme,
    collectionId: str(v.collectionId) && UUID.test(v.collectionId) ? v.collectionId.toLowerCase() : null,
    itemDisplayView: v.itemDisplayView === 'table' ? 'table' : 'card',
    shownMultiTabWarning: bool(v.shownMultiTabWarning) ? v.shownMultiTabWarning : d.shownMultiTabWarning,
    language: str(v.language, 35) && LOCALE.test(v.language) ? v.language : null,
    overrideFormatLocale: str(v.overrideFormatLocale, 35) && LOCALE.test(v.overrideFormatLocale) ? v.overrideFormatLocale : null,
    itemsPerTablePage: PAGE_SIZES.includes(v.itemsPerTablePage as PageSize) ? v.itemsPerTablePage as PageSize : d.itemsPerTablePage,
    tableHiddenColumns: strList(v.tableHiddenColumns) ? [...v.tableHiddenColumns] : d.tableHiddenColumns,
    tableColumnOrder: strList(v.tableColumnOrder) ? [...v.tableColumnOrder] : d.tableColumnOrder,
    showLocationItems: bool(v.showLocationItems) ? v.showLocationItems : d.showLocationItems,
    duplicate: {
      copyMaintenance: bool(dup.copyMaintenance) ? dup.copyMaintenance : d.duplicate.copyMaintenance,
      copyAttachments: bool(dup.copyAttachments) ? dup.copyAttachments : d.duplicate.copyAttachments,
      copyCustomFields: bool(dup.copyCustomFields) ? dup.copyCustomFields : d.duplicate.copyCustomFields,
      copyPrefix: str(dup.copyPrefix, 100) ? dup.copyPrefix : d.duplicate.copyPrefix,
    },
    printer: {
      tapeWidthMm: TAPE_WIDTHS.includes(pr.tapeWidthMm as never) ? pr.tapeWidthMm as PrinterSettings['tapeWidthMm'] : d.printer.tapeWidthMm,
      heightMm: typeof pr.heightMm === 'number' && pr.heightMm >= 0 && pr.heightMm <= 500 ? pr.heightMm : d.printer.heightMm,
      density: [1, 2, 3, 4, 5].includes(pr.density as number) ? pr.density as PrinterSettings['density'] : d.printer.density,
      autoCut: bool(pr.autoCut) ? pr.autoCut : d.printer.autoCut,
    },
    savedSearches: savedList(v.savedSearches) ?? d.savedSearches,
  }
}

/** Preferencias sin los campos locales del dispositivo (lo que se sincroniza). */
export type SyncedPreferences = Omit<ViewPreferences, (typeof DEVICE_LOCAL_KEYS)[number]>

export function toSynced(p: ViewPreferences): SyncedPreferences {
  // Copia profunda: la UI muta objetos anidados (duplicate, printer) y la
  // instantánea sincronizada no debe cambiar con ellos.
  const local = new Set<string>(DEVICE_LOCAL_KEYS)
  return Object.fromEntries(Object.entries(jsonClone(p)).filter(([k]) => !local.has(k))) as SyncedPreferences
}

export interface MergeResult<T> {
  merged: T
  /** Campos editados en ambos lados con valores distintos (gana el local). */
  conflicts: string[]
  /** Hay cambios locales que el servidor todavía no tiene. */
  localAhead: boolean
}

/**
 * Fusión a tres bandas campo a campo: `base` es lo último sincronizado,
 * `local` el estado del dispositivo y `remote` lo leído del servidor.
 *
 *  - Solo cambió un lado: se toma ese lado.
 *  - Cambiaron ambos al mismo valor: sin conflicto.
 *  - Cambiaron ambos a valores distintos: gana el local (la edición más
 *    reciente de quien está usando este dispositivo) y se informa el campo.
 */
export function threeWayMerge<T extends object>(base: T, local: T, remote: T): MergeResult<T> {
  const b = base as Record<string, unknown>
  const l = local as Record<string, unknown>
  const r = remote as Record<string, unknown>
  const merged: Record<string, unknown> = {}
  const conflicts: string[] = []
  let localAhead = false
  const keys = new Set([...Object.keys(b), ...Object.keys(l), ...Object.keys(r)])
  for (const k of [...keys].sort()) {
    const localChanged = !jsonEqual(l[k], b[k])
    const remoteChanged = !jsonEqual(r[k], b[k])
    let value: unknown
    if (localChanged && remoteChanged && !jsonEqual(l[k], r[k])) {
      conflicts.push(k)
      value = l[k]
      localAhead = true
    }
    else if (localChanged) {
      value = l[k]
      if (!jsonEqual(l[k], r[k])) localAhead = true
    }
    else {
      value = r[k]
    }
    if (value !== undefined) merged[k] = jsonClone(value)
  }
  return { merged: merged as T, conflicts, localAhead }
}
