<script setup lang="ts">
import { SwitchRoot, SwitchThumb } from 'reka-ui'

/** Interruptor en píldora con cápsula de cristal. */
defineProps<{ id?: string, disabled?: boolean, label?: string }>()
const model = defineModel<boolean>({ default: false })
</script>

<template>
  <SwitchRoot
    :id="id"
    v-model="model"
    :disabled="disabled"
    :aria-label="label"
    class="liquid-glass-pill relative inline-flex h-7 w-12 shrink-0 items-center rounded-full border border-white/10 bg-foreground/15 p-0.5 transition-colors duration-spring ease-spring data-[state=checked]:bg-primary disabled:opacity-50"
  >
    <SwitchThumb class="block size-6 rounded-full bg-white shadow-md transition-transform duration-spring ease-spring data-[state=checked]:translate-x-5" />
  </SwitchRoot>
</template>
