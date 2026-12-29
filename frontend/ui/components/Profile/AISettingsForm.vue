<script setup lang="ts">
import { Sparkles, Trash2, Undo2 } from 'lucide-vue-next'
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AISettingsResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import {
  AI_PROVIDER_LABELS, AI_PROVIDERS, type AIKeyStatus, type AIProviderId, type AISettingsForm,
  activeProvider, buildAIUpdate, DEFAULT_AI_MODELS, emptyDraft, hasInactiveKeys, providerHasKey,
} from '../../../domain/ai-settings'
import { Button } from '../ui/button'
import { Field } from '../ui/field'
import { Input } from '../ui/input'
import { Select } from '../ui/select'
import { notifyError, notifySuccess } from '../../lib/notify'

/**
 * IA externa del usuario (ADR-021): elige Gemini, Anthropic u OpenAI con
 * su propia API key y, opcionalmente, Cloud Vision para Gemini. Las claves
 * se envían una vez y el servidor las guarda cifradas: aquí solo se ve si
 * existen y sus últimos 4 caracteres.
 */
const { t } = useI18n()
const api = useUserApi()

const none: AIKeyStatus = { configured: false, keyHint: '', model: '' }
const saved = shallowRef<{ provider: string, keys: Record<AIProviderId, AIKeyStatus>, vision: AIKeyStatus }>({
  provider: '', keys: { gemini: none, anthropic: none, openai: none }, vision: none,
})
const form = ref<AISettingsForm>(blankForm())
const loading = ref(true)
const busy = ref(false)

function blankForm(): AISettingsForm {
  return { provider: '', keys: { gemini: emptyDraft(), anthropic: emptyDraft(), openai: emptyDraft() }, vision: emptyDraft() }
}

function apply(r: AISettingsResponse) {
  const status = (id: string): AIKeyStatus => {
    const p = r.providers.find(x => x.id === id)
    return p ? { configured: p.configured, keyHint: p.keyHint, model: p.model } : none
  }
  const keys = { gemini: status('gemini'), anthropic: status('anthropic'), openai: status('openai') }
  saved.value = { provider: r.provider, keys, vision: { configured: r.vision.configured, keyHint: r.vision.keyHint, model: '' } }
  form.value = {
    provider: (AI_PROVIDERS as readonly string[]).includes(r.provider) ? r.provider as AIProviderId : '',
    keys: { gemini: emptyDraft(keys.gemini.model), anthropic: emptyDraft(keys.anthropic.model), openai: emptyDraft(keys.openai.model) },
    vision: emptyDraft(),
  }
}

onMounted(async () => {
  try {
    apply(await api.user.aiSettings())
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    loading.value = false
  }
})

const providerOptions = computed(() => [
  { value: '', label: t('aiSettings.serverDefault') },
  ...AI_PROVIDERS.map(p => ({ value: p, label: AI_PROVIDER_LABELS[p] })),
])
const missingKey = computed(() => !providerHasKey(form.value, saved.value.keys))
const inactiveKeys = computed(() => hasInactiveKeys(form.value, saved.value.keys))
const providerError = computed(() => {
  if (missingKey.value) return t('aiSettings.missingKey')
  return inactiveKeys.value ? t('aiSettings.inactiveKeys') : null
})

// Escribir una clave sin proveedor elegido lo activa: se ve en el selector
// antes de guardar y la persona puede cambiarlo.
watch(() => AI_PROVIDERS.map(p => form.value.keys[p].key.trim() !== ''), () => {
  if (form.value.provider === '') form.value.provider = activeProvider(form.value)
})

function statusText(s: AIKeyStatus, removing: boolean): string {
  if (removing) return t('aiSettings.willRemove')
  return s.configured ? t('aiSettings.configured', { hint: s.keyHint || '••••' }) : t('aiSettings.notConfigured')
}

async function save() {
  if (missingKey.value) return
  busy.value = true
  try {
    apply(await api.user.updateAiSettings(buildAIUpdate(form.value, saved.value)))
    notifySuccess(t('aiSettings.saved'))
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <form class="liquid-glass-surface space-y-4 p-5" data-testid="ai-settings" @submit.prevent="save">
    <div class="space-y-1">
      <h2 class="flex items-center gap-2 text-lg font-semibold">
        <Sparkles class="size-5" aria-hidden="true" /> {{ t('aiSettings.title') }}
      </h2>
      <p class="vibrancy text-sm">
        {{ t('aiSettings.help') }}
      </p>
    </div>

    <Field :label="t('aiSettings.provider')" for="ai-provider" :error="providerError">
      <Select id="ai-provider" v-model="form.provider" :options="providerOptions" :disabled="loading" />
    </Field>

    <fieldset v-for="p in AI_PROVIDERS" :key="p" class="glass-thin grid gap-3 rounded-2xl p-3 sm:grid-cols-2" :data-testid="`ai-provider-${p}`">
      <legend class="sr-only">
        {{ AI_PROVIDER_LABELS[p] }}
      </legend>
      <div class="flex items-center justify-between gap-2 sm:col-span-2">
        <span class="text-sm font-medium">{{ AI_PROVIDER_LABELS[p] }}</span>
        <span class="flex items-center gap-1">
          <span class="vibrancy text-xs" :data-testid="`ai-status-${p}`">{{ statusText(saved.keys[p], form.keys[p].remove) }}</span>
          <Button
            v-if="saved.keys[p].configured"
            type="button"
            variant="ghost"
            size="icon"
            :class="form.keys[p].remove ? '' : 'text-destructive'"
            :aria-label="form.keys[p].remove ? t('aiSettings.keep') : t('aiSettings.remove')"
            @click="form.keys[p].remove = !form.keys[p].remove"
          >
            <Undo2 v-if="form.keys[p].remove" aria-hidden="true" />
            <Trash2 v-else aria-hidden="true" />
          </Button>
        </span>
      </div>
      <Field :label="saved.keys[p].configured ? t('aiSettings.replaceKey') : t('aiSettings.apiKey')" :for="`ai-key-${p}`">
        <Input :id="`ai-key-${p}`" v-model="form.keys[p].key" type="password" autocomplete="off" maxlength="512" spellcheck="false" />
      </Field>
      <Field :label="t('aiSettings.model')" :for="`ai-model-${p}`" :hint="t('aiSettings.modelHint', { model: DEFAULT_AI_MODELS[p] })">
        <Input :id="`ai-model-${p}`" v-model="form.keys[p].model" :placeholder="DEFAULT_AI_MODELS[p]" maxlength="100" autocomplete="off" spellcheck="false" />
      </Field>
    </fieldset>

    <fieldset class="glass-thin grid gap-3 rounded-2xl p-3" data-testid="ai-provider-vision">
      <legend class="sr-only">
        Google Cloud Vision
      </legend>
      <div class="flex items-center justify-between gap-2">
        <span class="text-sm font-medium">Google Cloud Vision</span>
        <span class="flex items-center gap-1">
          <span class="vibrancy text-xs">{{ statusText(saved.vision, form.vision.remove) }}</span>
          <Button
            v-if="saved.vision.configured"
            type="button"
            variant="ghost"
            size="icon"
            :class="form.vision.remove ? '' : 'text-destructive'"
            :aria-label="form.vision.remove ? t('aiSettings.keep') : t('aiSettings.remove')"
            @click="form.vision.remove = !form.vision.remove"
          >
            <Undo2 v-if="form.vision.remove" aria-hidden="true" />
            <Trash2 v-else aria-hidden="true" />
          </Button>
        </span>
      </div>
      <Field :label="saved.vision.configured ? t('aiSettings.replaceKey') : t('aiSettings.apiKey')" for="ai-key-vision" :hint="t('aiSettings.visionHint')">
        <Input id="ai-key-vision" v-model="form.vision.key" type="password" autocomplete="off" maxlength="512" spellcheck="false" />
      </Field>
    </fieldset>

    <div class="flex justify-end">
      <Button type="submit" :disabled="loading || busy || missingKey" data-testid="ai-settings-save">
        {{ t('common.save') }}
      </Button>
    </div>
  </form>
</template>
