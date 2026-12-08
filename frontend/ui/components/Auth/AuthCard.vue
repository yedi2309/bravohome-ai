<script setup lang="ts">
import AppLogo from '../App/AppLogo.vue'
import ThemeToggle from '../App/ThemeToggle.vue'

/** Tarjeta central de cristal de las páginas sin sesión. */
defineProps<{ title: string, subtitle?: string }>()
</script>

<template>
  <div class="flex min-h-dvh flex-col items-center justify-center gap-6 px-4 py-10">
    <div class="flex w-full max-w-md items-center justify-between">
      <AppLogo />
      <ThemeToggle />
    </div>
    <section class="liquid-glass-surface glass-selected w-full max-w-md space-y-6 rounded-[32px] p-6 md:p-8">
      <header class="space-y-1">
        <h1 class="text-2xl font-bold md:text-3xl">
          {{ title }}
        </h1>
        <p v-if="subtitle" class="vibrancy text-sm">
          {{ subtitle }}
        </p>
      </header>
      <slot />
    </section>
    <slot name="after" />
  </div>
</template>
