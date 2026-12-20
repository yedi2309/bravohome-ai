<script setup lang="ts">
import { Plus } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'

/**
 * Etiquetas que propuso la IA y no existen en la colección. Cada botón
 * emite `accept` con los nombres elegidos; quien lo usa las crea. La IA no
 * crea nada por sí sola: hace falta el clic de la persona.
 */
defineProps<{ names: readonly string[] }>()
const emit = defineEmits<{ accept: [names: string[]] }>()
const { t } = useI18n()
</script>

<template>
  <div v-if="names.length" class="mt-2 flex flex-wrap items-center gap-1.5 px-1" data-testid="ai-new-tags">
    <span class="vibrancy text-xs">{{ t('ai.newTags') }}</span>
    <button v-for="n in names" :key="n" type="button" class="glass-thin glass-press inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-medium" :aria-label="t('ai.addTag', { tag: n })" @click="emit('accept', [n])">
      <Plus class="size-3" aria-hidden="true" /> {{ n }}
    </button>
    <button v-if="names.length > 1" type="button" class="px-1.5 text-xs font-medium text-primary hover:underline" @click="emit('accept', [...names])">
      {{ t('ai.addAllTags') }}
    </button>
  </div>
</template>
