<script setup lang="ts">
import { ChevronLeft, ChevronRight, ImageDown, Loader2 } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { dataUrlToBlob } from '../../../adapters/browser/images'
import type { EntityResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { openDialog } from '../../composables/use-dialogs'
import { notifyError, notifySuccess } from '../../lib/notify'
import EntityThumb from './Thumb.vue'

/**
 * Galería de fotos de una entidad (principal primero). Con `searchable`
 * (artículos) el marco abre «Buscar fotos»: si no hay foto, todo el marco
 * es el botón; si la hay, un botón en la esquina. Las fotos elegidas se
 * suben al momento (la primera es la principal si no había ninguna).
 */
const props = defineProps<{ entity: EntityResponse, searchable?: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const api = useUserApi()
const i = ref(0)
const uploading = ref(false)
const photos = computed(() => props.entity.attachments.filter(a => a.type === 'photo').sort((a, b) => Number(b.primary) - Number(a.primary)))
const current = computed(() => photos.value[Math.min(i.value, photos.value.length - 1)])

async function findPhotos() {
  if (uploading.value) return
  const e = props.entity
  const urls = await openDialog('image-search', { query: [e.manufacturer, e.name, e.modelNumber].filter(Boolean).join(' ') })
  if (!urls?.length) return
  uploading.value = true
  let primary = !photos.value.some(p => p.primary)
  let added = 0
  try {
    // En serie: SQLite admite un escritor a la vez.
    for (const url of urls) {
      let blob: Blob
      try {
        blob = dataUrlToBlob(url)
      }
      catch {
        continue
      }
      await api.items.uploadAttachment(e.id, blob, { type: 'photo', primary, name: `${e.name}.jpg` })
      primary = false
      added++
    }
    if (added) notifySuccess(t('common.saved'))
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    uploading.value = false
    if (added) {
      i.value = 0
      emit('changed')
    }
  }
}
</script>

<template>
  <div class="liquid-glass-surface relative aspect-square overflow-hidden md:aspect-[4/3]">
    <img v-if="current" :src="api.items.attachmentUrl(entity.id, current.id)" :alt="current.title || entity.name" class="size-full object-contain">
    <button
      v-else-if="searchable"
      type="button"
      class="group grid size-full place-items-center rounded-[inherit] transition hover:bg-foreground/5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring disabled:cursor-wait"
      :disabled="uploading"
      data-testid="gallery-find-photos"
      @click="findPhotos"
    >
      <span class="flex flex-col items-center gap-3 px-6 text-center">
        <Loader2 v-if="uploading" class="size-10 animate-spin opacity-60" aria-hidden="true" />
        <ImageDown v-else class="size-10 opacity-40 transition group-hover:opacity-70" aria-hidden="true" />
        <span class="text-sm font-medium opacity-70 group-hover:opacity-100">{{ uploading ? t('common.loading') : t('ai.imageSearchEmptyFrame') }}</span>
      </span>
    </button>
    <EntityThumb v-else :entity="entity" />
    <button
      v-if="searchable && current"
      type="button"
      class="glass liquid-glass-pill absolute right-3 top-3 inline-flex h-9 items-center gap-1.5 px-3 text-xs font-medium disabled:cursor-wait"
      :disabled="uploading"
      :aria-label="t('ai.imageSearch')"
      :title="t('ai.imageSearch')"
      data-testid="gallery-find-photos"
      @click="findPhotos"
    >
      <Loader2 v-if="uploading" class="size-4 animate-spin" aria-hidden="true" />
      <ImageDown v-else class="size-4" aria-hidden="true" />
      <span class="hidden sm:inline">{{ t('ai.imageSearch') }}</span>
    </button>
    <template v-if="photos.length > 1">
      <button type="button" class="glass liquid-glass-pill absolute inset-y-0 left-3 my-auto grid size-9 place-items-center" :aria-label="t('table.prev')" @click="i = (i - 1 + photos.length) % photos.length">
        <ChevronLeft class="size-4" aria-hidden="true" />
      </button>
      <button type="button" class="glass liquid-glass-pill absolute inset-y-0 right-3 my-auto grid size-9 place-items-center" :aria-label="t('table.next')" @click="i = (i + 1) % photos.length">
        <ChevronRight class="size-4" aria-hidden="true" />
      </button>
      <span class="glass absolute bottom-3 left-1/2 -translate-x-1/2 rounded-full px-2.5 py-0.5 text-xs tabular-nums">{{ i + 1 }} / {{ photos.length }}</span>
    </template>
  </div>
</template>
