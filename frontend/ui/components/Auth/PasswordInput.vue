<script setup lang="ts">
import { Eye, EyeOff } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { passwordStrength } from '../../../domain/password'
import { Input } from '../ui/input'

/** Contraseña con mostrar/ocultar y medidor de fortaleza opcional (NIST: sin reglas de composición). */
const props = defineProps<{ id: string, autocomplete: string, meter?: boolean }>()
const model = defineModel<string>({ default: '' })
const { t } = useI18n()
const visible = ref(false)
const score = computed(() => passwordStrength(model.value))
const colors = ['bg-destructive', 'bg-orange-500', 'bg-yellow-500', 'bg-lime-500', 'bg-green-600']
</script>

<template>
  <div class="space-y-2">
    <div class="relative">
      <Input :id="props.id" v-model="model" :type="visible ? 'text' : 'password'" :autocomplete="autocomplete" required maxlength="128" class="pr-12" />
      <button
        type="button"
        class="absolute right-2 top-1/2 grid size-8 -translate-y-1/2 place-items-center rounded-full hover:bg-foreground/10"
        :aria-label="visible ? t('auth.hidePassword') : t('auth.showPassword')"
        :aria-pressed="visible"
        @click="visible = !visible"
      >
        <EyeOff v-if="visible" class="size-4" aria-hidden="true" />
        <Eye v-else class="size-4" aria-hidden="true" />
      </button>
    </div>
    <div v-if="meter && model" class="flex items-center gap-2" aria-live="polite">
      <div class="flex flex-1 gap-1" aria-hidden="true">
        <span v-for="i in 4" :key="i" class="h-1.5 flex-1 rounded-full" :class="i <= score ? colors[score] : 'bg-foreground/10'" />
      </div>
      <span class="vibrancy text-xs">{{ t(`auth.strength.${score}`) }}</span>
    </div>
  </div>
</template>
