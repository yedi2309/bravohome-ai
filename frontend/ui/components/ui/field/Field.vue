<script setup lang="ts">
import { Label } from '../label'

/** Etiqueta + control + ayuda o error (asociados por id para lectores). */
defineProps<{ label: string, for?: string, error?: string | null, hint?: string }>()
</script>

<template>
  <div class="space-y-1.5">
    <Label :for="$props.for" class="px-1">{{ label }}</Label>
    <slot />
    <p v-if="error" :id="$props.for ? `${$props.for}-error` : undefined" class="px-1 text-xs text-destructive" role="alert">
      {{ error }}
    </p>
    <p v-else-if="hint" class="vibrancy px-1 text-xs">
      {{ hint }}
    </p>
  </div>
</template>
