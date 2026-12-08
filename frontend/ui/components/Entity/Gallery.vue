<script setup lang="ts">
import { ChevronLeft, ChevronRight } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { EntityResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import EntityThumb from './Thumb.vue'

/** Galería de fotos de una entidad (principal primero). */
const props = defineProps<{ entity: EntityResponse }>()
const { t } = useI18n()
const api = useUserApi()
const i = ref(0)
const photos = computed(() => props.entity.attachments.filter(a => a.type === 'photo').sort((a, b) => Number(b.primary) - Number(a.primary)))
const current = computed(() => photos.value[Math.min(i.value, photos.value.length - 1)])
</script>

<template>
  <div class="liquid-glass-surface relative aspect-square overflow-hidden md:aspect-[4/3]">
    <img v-if="current" :src="api.items.attachmentUrl(entity.id, current.id)" :alt="current.title || entity.name" class="size-full object-contain">
    <EntityThumb v-else :entity="entity" />
    <template v-if="photos.length > 1">
      <button type="button" class="glass liquid-glass-pill absolute left-3 top-1/2 grid size-9 -translate-y-1/2 place-items-center" :aria-label="t('table.prev')" @click="i = (i - 1 + photos.length) % photos.length">
        <ChevronLeft class="size-4" aria-hidden="true" />
      </button>
      <button type="button" class="glass liquid-glass-pill absolute right-3 top-1/2 grid size-9 -translate-y-1/2 place-items-center" :aria-label="t('table.next')" @click="i = (i + 1) % photos.length">
        <ChevronRight class="size-4" aria-hidden="true" />
      </button>
      <span class="glass absolute bottom-3 left-1/2 -translate-x-1/2 rounded-full px-2.5 py-0.5 text-xs tabular-nums">{{ i + 1 }} / {{ photos.length }}</span>
    </template>
  </div>
</template>
