<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '../../../lib/utils'

/** Tarjeta de cristal: squircle de 28px y sombra ambiental difusa. */
const props = defineProps<{
  class?: HTMLAttributes['class']
  /** Pulsable: escala con física de resorte al pasar y al pulsar. */
  interactive?: boolean
}>()
</script>

<template>
  <div :class="cn('liquid-glass-surface text-card-foreground', props.interactive && 'glass-press cursor-pointer', props.class)">
    <slot />
  </div>
</template>
