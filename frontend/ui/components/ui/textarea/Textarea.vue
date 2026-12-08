<script setup lang="ts">
import { cn } from '../../../lib/utils'

const props = defineProps<{ class?: string, rows?: number }>()
const model = defineModel<string>()
</script>

<template>
  <textarea
    v-model="model"
    :rows="rows ?? 4"
    :class="cn('glass-thin w-full rounded-2xl px-4 py-3 text-sm text-foreground placeholder:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring', props.class)"
  />
</template>
