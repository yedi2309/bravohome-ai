<script setup lang="ts">
import { ExternalLink, Loader2, Plus, Search } from 'lucide-vue-next'
import { ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ImageCandidateResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useDialog } from '../../composables/use-dialogs'
import { errorMessage } from '../../lib/notify'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Input } from '../ui/input'

/**
 * "Buscar fotos": busca fotos del producto por su descripción (Wikipedia,
 * Commons y SearXNG opcional). El backend las devuelve ya descargadas con
 * la guardia SSRF; un clic en una foto la añade y cierra el diálogo.
 */
const { t, locale } = useI18n()
const api = useUserApi()
const { open, params, close } = useDialog('image-search')
const query = ref('')
const busy = ref(false)
const searched = ref(false)
const error = ref<string | null>(null)
const results = shallowRef<ImageCandidateResponse[]>([])
let ctrl: AbortController | null = null

watch(open, (v) => {
  if (v) {
    query.value = (params.value?.query ?? '').trim().slice(0, 200)
    results.value = []
    searched.value = false
    error.value = null
    if (query.value.length >= 2) void run()
  }
  else {
    ctrl?.abort()
  }
})

async function run() {
  const q = query.value.trim()
  if (q.length < 2) return
  ctrl?.abort()
  busy.value = true
  error.value = null
  results.value = []
  ctrl = new AbortController()
  try {
    const r = await api.products.imageSearch({ query: q.slice(0, 200), language: locale.value }, ctrl.signal)
    results.value = r.filter(x => x.imageBase64.startsWith('data:image/'))
    searched.value = true
  }
  catch (err) {
    if ((err as Error).name !== 'AbortError') error.value = errorMessage(t, err)
  }
  finally {
    busy.value = false
  }
}

function pick(r: ImageCandidateResponse) {
  close([r.imageBase64])
}

function safeUrl(u: string): string | null {
  try {
    const url = new URL(u)
    return url.protocol === 'https:' || url.protocol === 'http:' ? url.href : null
  }
  catch {
    return null
  }
}
</script>

<template>
  <Dialog v-model:open="open" :title="t('ai.imageSearch')" :description="t('ai.imageSearchHelp')" size="lg">
    <form class="flex gap-2" @submit.prevent="run">
      <Input v-model="query" maxlength="200" :placeholder="t('ai.imageSearchPlaceholder')" :aria-label="t('ai.imageSearch')" class="flex-1" />
      <Button type="submit" :disabled="busy || query.trim().length < 2">
        <Loader2 v-if="busy" class="animate-spin" aria-hidden="true" />
        <Search v-else aria-hidden="true" />
        {{ busy ? t('ai.imageSearching') : t('ai.imageSearchRun') }}
      </Button>
    </form>
    <p v-if="error" class="mt-3 text-sm text-destructive" role="alert">
      {{ error }}
    </p>
    <p v-else-if="searched && !results.length" class="vibrancy mt-3 text-sm" role="status">
      {{ t('ai.imageSearchEmpty') }}
    </p>
    <ul v-if="results.length" class="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-3" data-testid="image-search-results">
      <li v-for="(r, i) in results" :key="i" class="space-y-1">
        <button
          type="button"
          class="group relative block aspect-square w-full overflow-hidden rounded-2xl bg-white ring-1 ring-border ring-offset-background transition hover:ring-4 hover:ring-primary focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-ring"
          :aria-label="t('ai.imageSearchSelect', { title: r.title })"
          :title="t('ai.imageSearchSelect', { title: r.title })"
          data-testid="image-search-pick"
          @click="pick(r)"
        >
          <img :src="r.imageBase64" :alt="r.title" class="size-full object-contain" loading="lazy">
          <span class="absolute right-2 top-2 grid size-7 place-items-center rounded-full bg-primary text-primary-foreground opacity-0 transition group-hover:opacity-100 group-focus-visible:opacity-100">
            <Plus class="size-4" aria-hidden="true" />
          </span>
        </button>
        <p class="truncate text-xs" :title="r.title">
          {{ r.title }}
        </p>
        <a v-if="safeUrl(r.source)" :href="safeUrl(r.source)!" target="_blank" rel="noopener noreferrer nofollow" class="inline-flex max-w-full items-center gap-1 text-xs text-primary hover:underline">
          <ExternalLink class="size-3 shrink-0" aria-hidden="true" />
          <span class="truncate">{{ t('ai.imageSearchSource', { provider: r.provider }) }}{{ r.license ? ` · ${r.license}` : '' }}</span>
        </a>
      </li>
    </ul>
    <p v-if="results.length" class="vibrancy mt-3 text-xs">
      {{ t('ai.imageSearchLicense') }}
    </p>
  </Dialog>
</template>
