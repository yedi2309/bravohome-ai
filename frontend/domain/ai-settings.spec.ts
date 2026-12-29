import { describe, expect, it } from 'vitest'
import {
  activeProvider, type AIKeyStatus, type AISettingsForm, buildAIUpdate, emptyDraft, hasInactiveKeys, providerHasKey,
} from './ai-settings'

const none: AIKeyStatus = { configured: false, keyHint: '', model: '' }
const saved = {
  provider: 'anthropic',
  keys: {
    gemini: none,
    anthropic: { configured: true, keyHint: 'WXYZ', model: 'claude-sonnet-5-5' },
    openai: none,
  },
  vision: { configured: true, keyHint: '5678', model: '' },
}

function form(overrides: Partial<AISettingsForm> = {}): AISettingsForm {
  return {
    provider: 'anthropic',
    keys: { gemini: emptyDraft(), anthropic: emptyDraft('claude-sonnet-5-5'), openai: emptyDraft() },
    vision: emptyDraft(),
    ...overrides,
  }
}

describe('buildAIUpdate', () => {
  it('sends only the provider when nothing changed', () => {
    expect(buildAIUpdate(form(), saved)).toEqual({ provider: 'anthropic' })
  })

  it('sends new keys trimmed and changed models', () => {
    const f = form({ provider: 'openai' })
    f.keys.openai = { key: '  sk-proj-new  ', model: 'gpt-5', remove: false }
    expect(buildAIUpdate(f, saved)).toEqual({ provider: 'openai', openaiKey: 'sk-proj-new', openaiModel: 'gpt-5' })
  })

  it('removes saved keys but never sends a removal for a key that does not exist', () => {
    const f = form({ provider: '' })
    f.keys.anthropic.remove = true
    f.keys.gemini.remove = true
    f.vision.remove = true
    expect(buildAIUpdate(f, saved)).toEqual({ provider: '', anthropicKey: '', visionKey: '' })
  })

  it('prefers a new key over a removal and clears a model set back to default', () => {
    const f = form()
    f.keys.anthropic = { key: 'sk-ant-new', model: '', remove: true }
    expect(buildAIUpdate(f, saved)).toEqual({ provider: 'anthropic', anthropicKey: 'sk-ant-new', anthropicModel: '' })
  })
})

describe('activeProvider', () => {
  it('activates the provider of a new key when none is chosen', () => {
    const f = form({ provider: '' })
    f.keys.gemini.key = 'AIza-new'
    expect(activeProvider(f)).toBe('gemini')
    expect(buildAIUpdate(f, saved)).toMatchObject({ provider: 'gemini', geminiKey: 'AIza-new' })
  })

  it('keeps an explicit choice and the server AI without new keys', () => {
    const f = form({ provider: 'anthropic' })
    f.keys.gemini.key = 'AIza-new'
    expect(activeProvider(f)).toBe('anthropic')
    expect(activeProvider(form({ provider: '' }))).toBe('')
  })
})

describe('hasInactiveKeys', () => {
  it('warns when saved keys are not used by the server AI', () => {
    expect(hasInactiveKeys(form({ provider: '' }), saved.keys)).toBe(true)
    expect(hasInactiveKeys(form(), saved.keys)).toBe(false)
    const f = form({ provider: '' })
    f.keys.anthropic.remove = true
    expect(hasInactiveKeys(f, saved.keys)).toBe(false)
  })
})

describe('providerHasKey', () => {
  it('accepts the server AI and providers with a saved or new key', () => {
    expect(providerHasKey(form({ provider: '' }), saved.keys)).toBe(true)
    expect(providerHasKey(form(), saved.keys)).toBe(true)
    const f = form({ provider: 'gemini' })
    f.keys.gemini.key = 'AIza-new'
    expect(providerHasKey(f, saved.keys)).toBe(true)
  })

  it('rejects a provider without key or whose key is being removed', () => {
    expect(providerHasKey(form({ provider: 'openai' }), saved.keys)).toBe(false)
    const f = form()
    f.keys.anthropic.remove = true
    expect(providerHasKey(f, saved.keys)).toBe(false)
  })
})
