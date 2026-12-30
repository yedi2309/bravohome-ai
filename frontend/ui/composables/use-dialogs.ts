import { computed, onBeforeUnmount, onMounted, shallowRef } from 'vue'

/**
 * DialogProvider (sección 5.3): registro tipado de los 33 diálogos de la
 * SPA. `openDialog(id, params)` devuelve una promesa con el resultado (o
 * `undefined` si se cancela); el componente del diálogo usa
 * `useDialog(id)` para saber si está abierto, leer sus parámetros y
 * cerrarse con un resultado. Los tipos de parámetros y resultados se
 * comprueban en compilación con `DialogParams` y `DialogResults`.
 */
export interface DialogParams {
  'command-palette': undefined
  'create-item': { parentId?: string | null, templateId?: string | null, draft?: ProductDraft } | undefined
  'create-location': { parentId?: string | null } | undefined
  'create-tag': { parentId?: string | null, name?: string } | undefined
  'create-template': undefined
  'create-label-template': undefined
  'create-maintenance': { entityIds: string[] }
  'edit-maintenance': { id: string, entityId: string, name: string, description: string, cost: number, scheduledDate: string, completedDate: string }
  'create-notifier': undefined
  'create-invite': undefined
  'create-api-key': undefined
  'create-collection': undefined
  'create-entity-type': { id?: string, name?: string, description?: string, icon?: string, isLocation?: boolean, defaultTemplateId?: string | null } | undefined
  'confirm': { title: string, message: string, confirm?: string, destructive?: boolean, typeToConfirm?: string }
  'duplicate-options': { name: string }
  'barcode-entry': undefined
  'scanner': { mode?: 'navigate' | 'barcode' } | undefined
  'product-results': { barcode: string }
  'ai-lookup': { prompt?: string } | undefined
  'picture-lookup': undefined
  'image-search': { query?: string } | undefined
  'apply-template': undefined
  'location-icon-picker': { name: string, icon: string }
  'bulk-move': { count: number }
  'bulk-tags': { common: string[], any: string[] }
  'bulk-maintenance': { count: number }
  'bulk-export': { count: number }
  'print-label': { entityIds: string[], kind: 'item' | 'location' }
  'ble-printer': { imageUrl?: string } | undefined
  'qr-code': { url: string, title: string }
  'attachment-edit': { title: string, type: string, primary: boolean, isPhoto: boolean }
  'attachment-link': { type?: string } | undefined
  'switch-collection': undefined
}

/** Campos que proponen los paneles de IA y el código de barras. */
export interface ProductDraft {
  name?: string
  description?: string
  manufacturer?: string
  modelNumber?: string
  purchaseFrom?: string
  purchasePrice?: number | null
  tags?: string[]
  imageBase64?: string
  barcode?: string
}

export interface DialogResults {
  'command-palette': true
  'create-item': { id: string }
  'create-location': { id: string }
  'create-tag': { id: string }
  'create-template': { id: string }
  'create-label-template': { id: string }
  'create-maintenance': { name: string, description: string, cost: number, scheduledDate: string, completedDate: string }
  'edit-maintenance': { name: string, description: string, cost: number, scheduledDate: string, completedDate: string }
  'create-notifier': { id: string }
  'create-invite': { token: string }
  'create-api-key': { token: string }
  'create-collection': { id: string }
  'create-entity-type': { id: string }
  'confirm': true
  'duplicate-options': { copyAttachments: boolean, copyCustomFields: boolean, copyMaintenance: boolean, copyPrefix: string, remember: boolean }
  'barcode-entry': ProductDraft
  'scanner': { text: string, format?: string }
  'product-results': ProductDraft
  'ai-lookup': ProductDraft
  'picture-lookup': ProductDraft
  /** Fotos elegidas, como data URL. */
  'image-search': string[]
  'apply-template': { templateId: string }
  'location-icon-picker': { icon: string }
  'bulk-move': { locationId: string }
  'bulk-tags': { add: string[], remove: string[] }
  'bulk-maintenance': { name: string, description: string, cost: number, scheduledDate: string, completedDate: string }
  'bulk-export': { format: 'csv' | 'json' }
  'print-label': true
  'ble-printer': true
  'qr-code': true
  'attachment-edit': { title: string, type: string, primary: boolean }
  'attachment-link': { title: string, url: string, type: string }
  'switch-collection': { id: string }
}

export type DialogID = keyof DialogParams

/** Los 33 identificadores (en orden estable, útil para tests). */
export const DIALOG_IDS = [
  'command-palette', 'create-item', 'create-location', 'create-tag', 'create-template', 'create-label-template',
  'create-maintenance', 'edit-maintenance', 'create-notifier', 'create-invite', 'create-api-key', 'create-collection',
  'create-entity-type', 'confirm', 'duplicate-options', 'barcode-entry', 'scanner', 'product-results', 'ai-lookup',
  'picture-lookup', 'apply-template', 'location-icon-picker', 'bulk-move', 'bulk-tags', 'bulk-maintenance',
  'bulk-export', 'print-label', 'ble-printer', 'qr-code', 'attachment-edit', 'switch-collection', 'image-search',
  'attachment-link',
] as const satisfies readonly DialogID[]

interface OpenDialog {
  id: DialogID
  params: unknown
  resolve: (result: unknown) => void
}

/** Pila de diálogos abiertos: un diálogo puede abrir otro encima. */
const stack = shallowRef<readonly OpenDialog[]>([])

export function openDialog<K extends DialogID>(id: K, ...params: undefined extends DialogParams[K] ? [params?: DialogParams[K]] : [params: DialogParams[K]]): Promise<DialogResults[K] | undefined> {
  // Abrir el mismo diálogo dos veces sustituye al anterior (que se cancela).
  closeDialog(id)
  return new Promise((resolve) => {
    stack.value = [...stack.value, { id, params: params[0], resolve: resolve as (r: unknown) => void }]
  })
}

export function closeDialog<K extends DialogID>(id: K, result?: DialogResults[K]): void {
  const entry = stack.value.find(d => d.id === id)
  if (!entry) return
  stack.value = stack.value.filter(d => d !== entry)
  entry.resolve(result)
}

export function isDialogOpen(id: DialogID): boolean {
  return stack.value.some(d => d.id === id)
}

export function useDialog<K extends DialogID>(id: K) {
  const entry = computed(() => stack.value.find(d => d.id === id))
  return {
    open: computed({
      get: () => entry.value !== undefined,
      set: (v: boolean) => {
        if (!v) closeDialog(id)
      },
    }),
    params: computed(() => entry.value?.params as DialogParams[K]),
    close: (result?: DialogResults[K]) => closeDialog(id, result),
  }
}

/** Solo para tests. */
export function resetDialogs(): void {
  for (const d of stack.value) d.resolve(undefined)
  stack.value = []
}

export interface Hotkey {
  key: string
  ctrl?: boolean
  shift?: boolean
  alt?: boolean
}

/** El foco está en un campo de texto (los atajos sin Ctrl no se disparan). */
function typing(target: EventTarget | null): boolean {
  const el = target as HTMLElement | null
  if (!el || typeof el.closest !== 'function') return false
  return el.isContentEditable || el.closest('input, textarea, select, [contenteditable="true"]') !== null
}

export function matchesHotkey(e: Pick<KeyboardEvent, 'key' | 'code' | 'ctrlKey' | 'metaKey' | 'shiftKey' | 'altKey' | 'target'>, h: Hotkey): boolean {
  const ctrl = e.ctrlKey || e.metaKey
  if (Boolean(h.ctrl) !== ctrl || Boolean(h.alt) !== e.altKey) return false
  if (h.shift !== undefined && h.shift !== e.shiftKey) return false
  if (!h.ctrl && typing(e.target)) return false
  // Con Shift, "1" llega como "!" en muchos teclados: se compara también el código físico.
  const digit = /^\d$/.test(h.key) ? `Digit${h.key}` : null
  return e.key === h.key || (digit !== null && e.code === digit) || (h.key === '`' && e.code === 'Backquote')
}

/**
 * `useDialogHotkey`: registra atajos de teclado mientras el componente está
 * montado. Command Palette: Ctrl+` ; creación directa: Shift+1/2/3.
 */
export function useDialogHotkey(bindings: readonly [Hotkey, () => void][]): void {
  const handler = (e: KeyboardEvent) => {
    for (const [h, run] of bindings) {
      if (matchesHotkey(e, h)) {
        e.preventDefault()
        run()
        return
      }
    }
  }
  onMounted(() => window.addEventListener('keydown', handler))
  onBeforeUnmount(() => window.removeEventListener('keydown', handler))
}
