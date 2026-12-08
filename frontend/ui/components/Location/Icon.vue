<script setup lang="ts">
import { computed } from 'vue'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { DEFAULT_LOCATION_ICON, matchLocationIcon, parseIconRef } from '../../../domain/location-icons'
import { cn } from '../../lib/utils'
import { MDI_ICONS } from './icon-map'

/**
 * Icono de cristal de una ubicación (sección 5.4.5): mosaico translúcido con
 * gradiente de dos paradas (`.glass-icon`). Sin icono propio, se elige por
 * palabras clave del nombre. Los iconos subidos (`custom:<sha256>.<ext>`) se
 * sirven desde el backend ya saneados.
 */
const props = withDefaults(defineProps<{
  icon?: string | null
  name?: string
  size?: 'sm' | 'md' | 'lg' | 'xl'
  /** Sin mosaico de cristal (solo el glifo). */
  plain?: boolean
  class?: string
}>(), { icon: '', name: '', size: 'md', class: undefined })

const api = useUserApi()
const ref_ = computed(() => parseIconRef(props.icon))
const component = computed(() => {
  const r = ref_.value
  if (r.kind === 'iconify') {
    const c = MDI_ICONS[`${r.prefix}:${r.name}`]
    if (c) return c
  }
  if (r.kind === 'custom') return null
  return MDI_ICONS[matchLocationIcon(props.name) ?? DEFAULT_LOCATION_ICON] ?? null
})
const src = computed(() => (ref_.value.kind === 'custom' ? api.locationIcons.url(ref_.value.file) : null))

const box = computed(() => ({ sm: 'size-8 rounded-[10px]', md: 'size-10 rounded-[13px]', lg: 'size-14 rounded-[18px]', xl: 'size-20 rounded-[24px]' }[props.size]))
const glyph = computed(() => ({ sm: 'size-4', md: 'size-5', lg: 'size-7', xl: 'size-10' }[props.size]))
</script>

<template>
  <span :class="cn(plain ? 'inline-grid place-items-center' : 'glass-icon shrink-0', !plain && box, props.class)" aria-hidden="true">
    <img v-if="src" :src="src" alt="" :class="cn(glyph, 'object-contain')" loading="lazy" decoding="async">
    <component :is="component" v-else-if="component" :class="glyph" />
  </span>
</template>
