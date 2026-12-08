<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '../../../lib/utils'

const props = defineProps<{ class?: HTMLAttributes['class'] }>()
const model = defineModel<string | number | null>()
</script>

<template>
  <input
    v-model="model"
    :class="cn(
      'glass-thin flex h-11 w-full rounded-2xl px-4 py-2 text-sm text-foreground placeholder:text-muted-foreground',
      'transition-shadow duration-spring ease-spring focus-visible:ring-2 focus-visible:ring-ring',
      'disabled:cursor-not-allowed disabled:opacity-50 file:border-0 file:bg-transparent file:text-sm file:font-medium',
      props.class,
    )"
  >
</template>
