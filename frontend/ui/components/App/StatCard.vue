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
    :class="cn('liquid-glass-surface flex items-center gap-4 p-5 text-card-foreground', to && 'glass-press')"
  >
    <span v-if="icon" class="glass-icon size-12 shrink-0">
      <component :is="icon" class="size-6" aria-hidden="true" />
    </span>
    <div class="min-w-0">
      <p class="vibrancy truncate text-xs font-medium uppercase tracking-wide">
        {{ label }}
      </p>
      <p class="truncate text-2xl font-semibold tracking-tightest">
        {{ value }}
      </p>
      <p v-if="hint" class="truncate text-xs text-muted-foreground">
        {{ hint }}
      </p>
    </div>
  </component>
</template>
