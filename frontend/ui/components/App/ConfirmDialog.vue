<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDialog } from '../../composables/use-dialogs'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Input } from '../ui/input'

/**
 * Confirmación genérica. Con `typeToConfirm` (Danger Zone) exige escribir el
 * texto indicado antes de habilitar el botón.
 */
const { t } = useI18n()
const { open, params, close } = useDialog('confirm')
const typed = ref('')
watch(open, () => {
  typed.value = ''
})
const ok = computed(() => !params.value?.typeToConfirm || typed.value.trim() === params.value.typeToConfirm)
</script>

<template>
  <Dialog v-model:open="open" :title="params?.title ?? ''" :description="params?.message" size="sm">
    <div v-if="params?.typeToConfirm" class="space-y-2">
      <p class="text-sm">
        {{ t('confirm.typeToConfirm', { text: params.typeToConfirm }) }}
      </p>
      <Input v-model="typed" :aria-label="t('confirm.typeToConfirm', { text: params.typeToConfirm })" autocomplete="off" data-testid="confirm-input" />
    </div>
    <template #footer>
      <Button variant="secondary" @click="close()">
        {{ t('common.cancel') }}
      </Button>
      <Button :variant="params?.destructive ? 'destructive' : 'default'" :disabled="!ok" data-testid="confirm-ok" @click="close(true)">
        {{ params?.confirm ?? t('common.confirm') }}
      </Button>
    </template>
  </Dialog>
</template>
