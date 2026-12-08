<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { gtinChecksumOk } from '../../../domain/scan'
import { openDialog, useDialog } from '../../composables/use-dialogs'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Field } from '../ui/field'
import { Input } from '../ui/input'

/**
 * Introducir un código de barras a mano (`Item/BarcodeModal.vue`): valida el
 * dígito de control y busca el producto en las fuentes del backend.
 */
const { t } = useI18n()
const { open, close } = useDialog('barcode-entry')
const code = ref('')
watch(open, (v) => {
  if (v) code.value = ''
})
const digits = computed(() => code.value.replace(/\D/g, ''))
const valid = computed(() => /^\d{8,14}$/.test(digits.value) && gtinChecksumOk(digits.value))

async function submit() {
  if (!valid.value) return
  const draft = await openDialog('product-results', { barcode: digits.value })
  close(draft ? { ...draft, barcode: digits.value } : undefined)
}
</script>

<template>
  <Dialog v-model:open="open" :title="t('barcode.title')" :description="t('barcode.help')" size="sm">
    <form id="barcode-form" @submit.prevent="submit">
      <Field :label="t('barcode.code')" for="barcode-code" :error="digits.length >= 8 && !valid ? t('barcode.invalid') : null">
        <Input id="barcode-code" v-model="code" inputmode="numeric" autocomplete="off" maxlength="20" placeholder="4006381333931" />
      </Field>
    </form>
    <template #footer>
      <Button variant="secondary" @click="close()">
        {{ t('common.cancel') }}
      </Button>
      <Button type="submit" form="barcode-form" :disabled="!valid">
        {{ t('common.search') }}
      </Button>
    </template>
  </Dialog>
</template>
