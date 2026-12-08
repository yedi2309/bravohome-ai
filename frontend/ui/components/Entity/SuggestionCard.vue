<script setup lang="ts">
import { AlertTriangle, ExternalLink } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import type { ProductSuggestionResponse } from '../../../adapters/api/types/data-contracts'
import { useFormat } from '../../lib/format'
import { Button } from '../ui/button'

/**
 * Propuesta de la IA para revisión humana (OWASP LLM09): se muestran los
 * datos y las fuentes; nada se guarda hasta que el usuario pulsa "Aplicar"
 * y después "Crear".
 */
defineProps<{ s: ProductSuggestionResponse }>()
const emit = defineEmits<{ apply: [] }>()
const { t } = useI18n()
const { money } = useFormat()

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
  <div class="glass-thin space-y-3 rounded-3xl p-4">
    <div class="flex gap-3">
      <img v-if="s.imageBase64" :src="s.imageBase64" alt="" class="size-20 shrink-0 rounded-2xl bg-white object-contain">
      <div class="min-w-0 flex-1 space-y-0.5">
        <p class="font-semibold">
          {{ s.name || '—' }}
        </p>
        <p class="vibrancy text-xs">
          {{ [s.manufacturer, s.modelNumber].filter(Boolean).join(' · ') }}
        </p>
        <p v-if="s.purchasePrice !== null" class="text-sm">
          {{ money(s.purchasePrice, s.currency) }}<span v-if="s.purchaseFrom" class="vibrancy"> · {{ s.purchaseFrom }}</span>
        </p>
      </div>
    </div>
    <p v-if="s.description" class="line-clamp-4 whitespace-pre-line text-sm">
      {{ s.description }}
    </p>
    <div v-if="s.tags.length" class="flex flex-wrap gap-1">
      <span v-for="tag in s.tags" :key="tag" class="glass-thin rounded-full px-2 py-0.5 text-xs">{{ tag }}</span>
    </div>
    <p v-if="s.warning" class="flex items-start gap-2 text-xs text-amber-600 dark:text-amber-400">
      <AlertTriangle class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" /> {{ s.warning }}
    </p>
    <ul v-if="s.sources.length" class="space-y-0.5 text-xs">
      <li v-for="src in s.sources.slice(0, 5)" :key="src">
        <a v-if="safeUrl(src)" :href="safeUrl(src)!" target="_blank" rel="noopener noreferrer nofollow" class="inline-flex max-w-full items-center gap-1 text-primary hover:underline">
          <ExternalLink class="size-3 shrink-0" aria-hidden="true" /><span class="truncate">{{ src }}</span>
        </a>
      </li>
    </ul>
    <p class="vibrancy text-[11px]">
      {{ t('ai.reviewNotice') }}
    </p>
    <Button class="w-full" @click="emit('apply')">
      {{ t('ai.apply') }}
    </Button>
  </div>
</template>
