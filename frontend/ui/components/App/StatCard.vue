<script setup lang="ts">
import type { Component } from 'vue'
import { Card } from '../ui/card'

/** KPI del dashboard (sin librería de gráficos, sección 1.2). */
defineProps<{
  label: string
  value: string
  icon?: Component
  hint?: string
}>()
</script>

<template>
  <Card class="flex items-center gap-4 p-5">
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
  </Card>
</template>
