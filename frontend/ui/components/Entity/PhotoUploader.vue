<script setup lang="ts">
import { ImagePlus, RotateCw, Star, Trash2 } from 'lucide-vue-next'
import { onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { rotate90 } from '../../../adapters/browser/images'
import { makePhoto, type PendingPhoto } from './photos'

/**
 * Subida múltiple de fotos (`PhotoUploader.vue`, sección 5.4.1): rotación en
 * el cliente, borrado y elección de la foto principal antes de crear.
 */
const model = defineModel<PendingPhoto[]>({ default: () => [] })
/** id del input de fichero; el modal de creación usa `photo-uploader`, el gancho del sidecar bravohome-ai. */
defineProps<{ inputId?: string }>()
const { t } = useI18n()

function add(e: Event) {
  const input = e.target as HTMLInputElement
  const files = [...(input.files ?? [])].filter(f => f.type.startsWith('image/')).slice(0, 20)
  const hasPrimary = model.value.some(p => p.primary)
  model.value = [...model.value, ...files.map((f, i) => makePhoto(f, !hasPrimary && i === 0))]
  input.value = ''
}

async function rotate(p: PendingPhoto) {
  const blob = await rotate90(p.file)
  URL.revokeObjectURL(p.url)
  model.value = model.value.map(x => (x.id === p.id ? { ...x, file: blob, url: URL.createObjectURL(blob) } : x))
}

function remove(p: PendingPhoto) {
  URL.revokeObjectURL(p.url)
  const rest = model.value.filter(x => x.id !== p.id)
  if (p.primary && rest[0]) rest[0] = { ...rest[0], primary: true }
  model.value = rest
}

function setPrimary(p: PendingPhoto) {
  model.value = model.value.map(x => ({ ...x, primary: x.id === p.id }))
}

onBeforeUnmount(() => model.value.forEach(p => URL.revokeObjectURL(p.url)))
</script>

<template>
  <div class="space-y-2">
    <ul class="grid grid-cols-3 gap-2 sm:grid-cols-4">
      <li v-for="p in model" :key="p.id" class="group relative aspect-square overflow-hidden rounded-2xl bg-foreground/5">
        <img :src="p.url" alt="" class="size-full object-contain">
        <div class="absolute inset-x-1 bottom-1 flex justify-center gap-1">
          <button type="button" class="glass liquid-glass-pill grid size-8 place-items-center" :aria-label="t('photos.primary')" :aria-pressed="p.primary" @click="setPrimary(p)">
            <Star class="size-4" :class="p.primary ? 'fill-yellow-400 text-yellow-500' : ''" aria-hidden="true" />
          </button>
          <button type="button" class="glass liquid-glass-pill grid size-8 place-items-center" :aria-label="t('photos.rotate')" @click="rotate(p)">
            <RotateCw class="size-4" aria-hidden="true" />
          </button>
          <button type="button" class="glass liquid-glass-pill grid size-8 place-items-center text-destructive" :aria-label="t('common.delete')" @click="remove(p)">
            <Trash2 class="size-4" aria-hidden="true" />
          </button>
        </div>
      </li>
      <li>
        <label class="glass-thin glass-press flex aspect-square cursor-pointer flex-col items-center justify-center gap-1 rounded-2xl text-xs font-medium">
          <ImagePlus class="size-6 opacity-70" aria-hidden="true" />
          {{ t('photos.add') }}
          <input :id="inputId" type="file" accept="image/*" multiple class="sr-only" @change="add">
        </label>
      </li>
    </ul>
  </div>
</template>
