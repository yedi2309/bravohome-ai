<script setup lang="ts">
/** Cabecera de página: título con tracking ajustado, subtítulo y acciones. */
defineProps<{ title: string, subtitle?: string }>()
</script>

<template>
  <div class="mb-6 flex flex-wrap items-end justify-between gap-3">
    <div class="min-w-0 space-y-1">
      <slot name="before" />
      <h1 class="truncate text-3xl font-bold md:text-4xl">
        {{ title }}
      </h1>
      <p v-if="subtitle" class="vibrancy text-sm md:text-base">
        {{ subtitle }}
      </p>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <slot />
    </div>
  </div>
</template>
