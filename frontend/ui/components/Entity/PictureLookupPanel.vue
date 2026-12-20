<script setup lang="ts">
import { Camera, Loader2 } from 'lucide-vue-next'
import { ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { downscaleToDataUrl } from '../../../adapters/browser/images'
import type { ProductSuggestionResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useTagStore } from '../../../application/stores/tag-store'
import { useDialog } from '../../composables/use-dialogs'
import { useFormat } from '../../lib/format'
import { errorMessage } from '../../lib/notify'
import { Dialog } from '../ui/dialog'
import { suggestionToDraft } from './ai-draft'
import SuggestionCard from './SuggestionCard.vue'

/**
 * "Picture to AI" (`PictureLookupPanel.vue`): foto con la cámara trasera
 * (`capture="environment"`) -> Cloud Vision + Gemini. La foto se reduce en
 * el cliente antes de enviarse.
 */
const { t, locale } = useI18n()
const api = useUserApi()
const tags = useTagStore()
const { currency } = useFormat()
const { open, close } = useDialog('picture-lookup')
const preview = ref<string | null>(null)
const busy = ref(false)
const error = ref<string | null>(null)
const result = shallowRef<ProductSuggestionResponse | null>(null)
let ctrl: AbortController | null = null

watch(open, (v) => {
  if (v) {
    preview.value = null
    result.value = null
    error.value = null
  }
  else {
    ctrl?.abort()
  }
})

async function pick(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  ;(e.target as HTMLInputElement).value = ''
  if (!file) return
  busy.value = true
  error.value = null
  result.value = null
  ctrl = new AbortController()
  try {
    const image = await downscaleToDataUrl(file)
    preview.value = image
    await tags.ensure().catch(() => undefined)
    result.value = await api.products.pictureLookup({
      image, language: locale.value, currency: currency.value, existingTags: tags.allTags.map(x => x.name).slice(0, 500),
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
  <Dialog v-model:open="open" :title="t('ai.pictureTitle')" :description="t('ai.pictureHelp')" size="md">
    <div class="space-y-3">
      <label class="glass-thin glass-press flex cursor-pointer items-center justify-center gap-2 rounded-3xl p-6 text-sm font-medium">
        <Loader2 v-if="busy" class="size-5 animate-spin" aria-hidden="true" />
        <Camera v-else class="size-5" aria-hidden="true" />
        {{ busy ? t('ai.thinking') : t('ai.takePicture') }}
        <input type="file" accept="image/*" capture="environment" class="sr-only" :disabled="busy" @change="pick">
      </label>
      <img v-if="preview" :src="preview" alt="" class="mx-auto max-h-48 rounded-2xl">
      <p v-if="error" class="text-sm text-destructive" role="alert">
        {{ error }}
      </p>
      <p v-if="result?.vision?.bestGuess" class="vibrancy text-xs">
        {{ t('ai.visionGuess', { guess: result.vision.bestGuess }) }}
      </p>
      <SuggestionCard v-if="result" :s="result" @apply="close(suggestionToDraft(result, preview))" />
    </div>
  </Dialog>
</template>
