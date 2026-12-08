<script setup lang="ts">
import { computed } from 'vue'
import { Toaster as Sonner } from 'vue-sonner'
import 'vue-sonner/style.css'
import { usePreferences } from '../../../../application/composables/use-view-preferences-sync'
import { themeInfo } from '../../../../domain/themes'

/** Notificaciones con el material de cristal del tema activo. */
const prefs = usePreferences()
const theme = computed(() => (themeInfo(prefs.value.theme).dark ? 'dark' : 'light'))
</script>

<template>
  <Sonner
    :theme="theme"
    position="top-center"
    :toast-options="{
      class: 'liquid-glass-surface !rounded-3xl !text-foreground',
      descriptionClass: '!text-muted-foreground',
    }"
  />
</template>
