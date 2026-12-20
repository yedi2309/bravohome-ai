<script setup lang="ts">
import type { Component } from 'vue'
import { NuxtLink } from '#components'
import { cn } from '../../lib/utils'

/** KPI del dashboard (sin librería de gráficos, sección 1.2). Con `to` es un enlace. */
defineProps<{
  label: string
  value: string
  icon?: Component
  hint?: string
  to?: string
}>()
</script>

<template>
  <component
    :is="to ? NuxtLink : 'div'"
    :to="to"
    :class="cn('liquid-glass-surface flex flex-col items-start gap-3 p-4 text-card-foreground sm:flex-row sm:items-center sm:gap-4 sm:p-5', to && 'glass-press')"
  >
    <!-- En móvil (2 columnas) el icono va encima: así caben la etiqueta y el valor sin cortarse. -->
    <span v-if="icon" class="glass-icon size-10 shrink-0 sm:size-12">
      <component :is="icon" class="size-5 sm:size-6" aria-hidden="true" />
    </span>
    <div class="min-w-0 max-w-full">
      <p class="vibrancy break-words text-xs font-medium uppercase leading-tight tracking-wide">
        {{ label }}
      </p>
      <p class="break-words text-xl font-semibold tabular-nums tracking-tightest sm:text-2xl">
        {{ value }}
      </p>
      <p v-if="hint" class="truncate text-xs text-muted-foreground">
        {{ hint }}
      </p>
    </div>
  </component>
</template>
