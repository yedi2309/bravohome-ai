<script setup lang="ts">
import { Loader2, Sparkles } from 'lucide-vue-next'
import { ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ProductSuggestionResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useTagStore } from '../../../application/stores/tag-store'
import { useDialog } from '../../composables/use-dialogs'
import { useFormat } from '../../lib/format'
import { errorMessage } from '../../lib/notify'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Textarea } from '../ui/textarea'
import { suggestionToDraft } from './ai-draft'
import SuggestionCard from './SuggestionCard.vue'

/** "Get info with AI" (`AILookupPanel.vue`): Gemini + búsqueda web. */
const { t, locale } = useI18n()
const api = useUserApi()
const tags = useTagStore()
const { currency } = useFormat()
const { open, params, close } = useDialog('ai-lookup')
const prompt = ref('')
const busy = ref(false)
const error = ref<string | null>(null)
const result = shallowRef<ProductSuggestionResponse | null>(null)
let ctrl: AbortController | null = null

watch(open, (v) => {
  if (v) {
    prompt.value = params.value?.prompt ?? ''
    result.value = null
    error.value = null
  }
  else {
    ctrl?.abort()
  }
})

async function run() {
  if (!prompt.value.trim()) return
  busy.value = true
  error.value = null
  result.value = null
  ctrl = new AbortController()
  try {
    await tags.ensure().catch(() => undefined)
    result.value = await api.products.aiLookup({
      prompt: prompt.value.trim().slice(0, 2000), language: locale.value, currency: currency.value,
      existingTags: tags.allTags.map(x => x.name).slice(0, 500),
    }, ctrl.signal)
  }
  catch (err) {
    if ((err as Error).name !== 'AbortError') error.value = errorMessage(t, err)
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="open" :title="t('ai.lookupTitle')" :description="t('ai.lookupHelp')" size="md">
    <form class="space-y-3" @submit.prevent="run">
      <Textarea v-model="prompt" :rows="3" maxlength="2000" :placeholder="t('ai.lookupPlaceholder')" :aria-label="t('ai.lookupTitle')" />
      <Button type="submit" class="w-full" :disabled="busy || !prompt.trim()">
        <Loader2 v-if="busy" class="animate-spin" aria-hidden="true" />
        <Sparkles v-else aria-hidden="true" />
        {{ busy ? t('ai.thinking') : t('ai.ask') }}
      </Button>
    </form>
    <p v-if="error" class="mt-3 text-sm text-destructive" role="alert">
      {{ error }}
    </p>
    <SuggestionCard v-if="result" class="mt-3" :s="result" @apply="close(suggestionToDraft(result))" />
  </Dialog>
</template>
