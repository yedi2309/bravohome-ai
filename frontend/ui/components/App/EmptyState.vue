<script setup lang="ts">
import type { Component } from 'vue'

defineProps<{ icon?: Component, title: string, text?: string }>()
</script>

<template>
  <div class="liquid-glass-surface flex flex-col items-center gap-3 px-6 py-12 text-center">
    <span v-if="icon" class="glass-icon size-14">
      <component :is="icon" class="size-7" aria-hidden="true" />
    </span>
    <p class="text-lg font-semibold">
      {{ title }}
    </p>
    <p v-if="text" class="vibrancy max-w-md text-sm">
      {{ text }}
    </p>
    <slot />
  </div>
</template>
