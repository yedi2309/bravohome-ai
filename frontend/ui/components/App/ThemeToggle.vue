<script setup lang="ts">
import { Moon, Sun } from 'lucide-vue-next'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePreferences } from '../../../application/composables/use-view-preferences-sync'
import { themeInfo, toggleGlass } from '../../../domain/themes'
import { cn } from '../../lib/utils'

/**
 * Conmutador de un clic Light Glass / Dark Glass (sección 5.5). Cambia la
 * preferencia; el composition root aplica el tema al documento y la
 * sincroniza con el servidor.
 */
const props = defineProps<{ class?: string }>()
const { t } = useI18n()
const prefs = usePreferences()
const dark = computed(() => themeInfo(prefs.value.theme).dark)

function toggle() {
  prefs.value.theme = toggleGlass(prefs.value.theme)
}
</script>

<template>
  <button
    type="button"
    role="switch"
    :aria-checked="dark"
    :aria-label="t('theme.toggle')"
    :title="dark ? t('theme.light') : t('theme.dark')"
    :class="cn('glass liquid-glass-pill relative inline-flex h-10 w-[4.5rem] items-center p-1', props.class)"
    @click="toggle"
  >
    <span
      class="glass-selected liquid-glass-pill absolute top-1 grid size-8 place-items-center rounded-full transition-[left] duration-spring ease-spring"
      :class="dark ? 'left-[calc(100%-2.25rem)]' : 'left-1'"
    >
      <Moon v-if="dark" class="size-4" aria-hidden="true" />
      <Sun v-else class="size-4" aria-hidden="true" />
    </span>
  </button>
</template>
