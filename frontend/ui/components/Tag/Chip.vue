<script setup lang="ts">
import { X } from 'lucide-vue-next'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { readableTextOn } from '../../../domain/color'
import { MDI_ICONS } from '../Location/icon-map'

/** Chip de etiqueta con su color (texto con contraste WCAG) e icono. */
const props = defineProps<{ name: string, color?: string, icon?: string, removable?: boolean, to?: string }>()
const emit = defineEmits<{ remove: [] }>()
const { t } = useI18n()
const style = computed(() => (props.color
  ? { backgroundColor: props.color, color: readableTextOn(props.color) }
  : undefined))
const glyph = computed(() => (props.icon ? MDI_ICONS[props.icon] : undefined))
</script>

<template>
  <span
    class="inline-flex max-w-full items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-medium"
    :class="color ? '' : 'glass-thin text-foreground'"
    :style="style"
  >
    <component :is="glyph" v-if="glyph" class="size-3.5 shrink-0" aria-hidden="true" />
    <span class="truncate">{{ name }}</span>
    <button v-if="removable" type="button" class="-mr-1 rounded-full p-0.5 hover:bg-black/10" :aria-label="t('common.removeItem', { name })" @click="emit('remove')">
      <X class="size-3" aria-hidden="true" />
    </button>
  </span>
</template>
