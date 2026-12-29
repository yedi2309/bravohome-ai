/**
 * Ajustes de IA externa del usuario (ADR-021): proveedor activo, claves y
 * modelos. La SPA nunca recibe las claves guardadas, solo si existen y sus
 * últimos caracteres; este módulo decide qué campos se envían al guardar.
 */

export const AI_PROVIDERS = ['gemini', 'anthropic', 'openai'] as const
export type AIProviderId = (typeof AI_PROVIDERS)[number]

/** Modelo que usa el servidor si el campo de modelo se deja vacío. */
export const DEFAULT_AI_MODELS: Record<AIProviderId, string> = {
  gemini: 'gemini-3.8-flash',
  anthropic: 'claude-opus-5-5',
  openai: 'gpt-5-mini',
}

export const AI_PROVIDER_LABELS: Record<AIProviderId, string> = {
  gemini: 'Google Gemini',
  anthropic: 'Anthropic Claude',
  openai: 'OpenAI',
}

/** Estado guardado de una clave (lo que devuelve el servidor). */
export interface AIKeyStatus {
  configured: boolean
  keyHint: string
  model: string
}

/** Lo que la persona ha escrito o marcado en el formulario. */
export interface AIKeyDraft {
  /** Clave nueva; vacía = no cambiar la guardada. */
  key: string
  model: string
  remove: boolean
}

export interface AISettingsForm {
  provider: '' | AIProviderId
  keys: Record<AIProviderId, AIKeyDraft>
  vision: AIKeyDraft
}

export interface AISettingsUpdate {
  provider?: string
  geminiKey?: string
  anthropicKey?: string
  openaiKey?: string
  visionKey?: string
  geminiModel?: string
  anthropicModel?: string
  openaiModel?: string
}

const KEY_FIELD = { gemini: 'geminiKey', anthropic: 'anthropicKey', openai: 'openaiKey' } as const
const MODEL_FIELD = { gemini: 'geminiModel', anthropic: 'anthropicModel', openai: 'openaiModel' } as const

export function emptyDraft(model = ''): AIKeyDraft {
  return { key: '', model, remove: false }
}

/**
 * Cambios a enviar: solo los campos que la persona tocó. Una clave nueva
 * gana a "quitar"; un modelo igual al guardado no se envía; el proveedor se
 * envía siempre (es la elección visible del formulario).
 */
export function buildAIUpdate(
  form: AISettingsForm,
  saved: { provider: string, keys: Record<AIProviderId, AIKeyStatus>, vision: AIKeyStatus },
): AISettingsUpdate {
  const update: AISettingsUpdate = { provider: activeProvider(form) }
  for (const p of AI_PROVIDERS) {
    const draft = form.keys[p]
    const key = draft.key.trim()
    if (key) update[KEY_FIELD[p]] = key
    else if (draft.remove && saved.keys[p].configured) update[KEY_FIELD[p]] = ''
    const model = draft.model.trim()
    if (model !== saved.keys[p].model) update[MODEL_FIELD[p]] = model
  }
  const vision = form.vision.key.trim()
  if (vision) update.visionKey = vision
  else if (form.vision.remove && saved.vision.configured) update.visionKey = ''
  return update
}

/**
 * Proveedor que queda activo al guardar. Si la persona escribe una clave
 * nueva sin elegir proveedor, se activa el de esa clave: guardar una clave
 * que luego no se usa sería una trampa.
 */
export function activeProvider(form: AISettingsForm): '' | AIProviderId {
  if (form.provider !== '') return form.provider
  return AI_PROVIDERS.find(p => form.keys[p].key.trim() !== '') ?? ''
}

/**
 * Indica si hay claves guardadas que no se usan porque el proveedor activo
 * es el del servidor.
 */
export function hasInactiveKeys(form: AISettingsForm, saved: Record<AIProviderId, AIKeyStatus>): boolean {
  return activeProvider(form) === '' && AI_PROVIDERS.some(p => saved[p].configured && !form.keys[p].remove)
}

/**
 * Indica si el proveedor elegido tendrá clave tras guardar (el servidor
 * rechaza un proveedor activo sin clave).
 */
export function providerHasKey(form: AISettingsForm, saved: Record<AIProviderId, AIKeyStatus>): boolean {
  if (form.provider === '') return true
  const draft = form.keys[form.provider]
  if (draft.key.trim()) return true
  return saved[form.provider].configured && !draft.remove
}
