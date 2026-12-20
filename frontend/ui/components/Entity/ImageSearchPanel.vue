<script setup lang="ts">
import { Check, ExternalLink, Images, Loader2, Search } from 'lucide-vue-next'
import { computed, ref, shallowRef, watch } from 'vue'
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
 * la guardia SSRF; la persona elige cuáles añadir y se suben al guardar.
 */
const { t, locale } = useI18n()
const api = useUserApi()
const { open, params, close } = useDialog('image-search')
const query = ref('')
const busy = ref(false)
const searched = ref(false)
const error = ref<string | null>(null)
const results = shallowRef<ImageCandidateResponse[]>([])
const selected = ref<Set<number>>(new Set())
let ctrl: AbortController | null = null

const chosen = computed(() => results.value.filter((_, i) => selected.value.has(i)))

watch(open, (v) => {
  if (v) {
    query.value = (params.value?.query ?? '').trim().slice(0, 200)
    results.value = []
    selected.value = new Set()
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
  selected.value = new Set()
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

function toggle(i: number) {
  const s = new Set(selected.value)
  if (s.has(i)) s.delete(i)
  else s.add(i)
  selected.value = s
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
          class="relative block aspect-square w-full overflow-hidden rounded-2xl bg-white ring-offset-background transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          :class="selected.has(i) ? 'ring-4 ring-primary' : 'ring-1 ring-border hover:ring-primary/60'"
          :aria-pressed="selected.has(i)"
          :aria-label="t('ai.imageSearchSelect', { title: r.title })"
          @click="toggle(i)"
        >
          <img :src="r.imageBase64" :alt="r.title" class="size-full object-contain" loading="lazy">
          <span v-if="selected.has(i)" class="absolute right-2 top-2 grid size-6 place-items-center rounded-full bg-primary text-primary-foreground">
            <Check class="size-4" aria-hidden="true" />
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
    <template v-if="results.length">
      <p class="vibrancy mt-3 text-xs">
        {{ t('ai.imageSearchLicense') }}
      </p>
      <Button class="mt-3 w-full" :disabled="!chosen.length" data-testid="image-search-add" @click="close(chosen.map(x => x.imageBase64))">
        <Images aria-hidden="true" /> {{ t('ai.imageSearchAdd', { count: chosen.length }) }}
      </Button>
    </template>
  </Dialog>
</template>
