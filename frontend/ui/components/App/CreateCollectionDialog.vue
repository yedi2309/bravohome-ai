<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useCollections } from '../../../application/composables/use-collections'
import { useDialog } from '../../composables/use-dialogs'
import { notifyError } from '../../lib/notify'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Field } from '../ui/field'
import { Input } from '../ui/input'
import CurrencySelect from './CurrencySelect.vue'

/** Crea una colección nueva (el backend la inicializa con datos base). */
const { t } = useI18n()
const api = useUserApi()
const { reload } = useCollections()
const { open, close } = useDialog('create-collection')
const name = ref('')
const currency = ref('EUR')
const busy = ref(false)

watch(open, (v) => {
  if (v) name.value = ''
})

async function submit() {
  if (!name.value.trim()) return
  busy.value = true
  try {
    const g = await api.group.create({ name: name.value.trim(), currency: currency.value })
    await reload()
    close({ id: g.id })
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="open" :title="t('collection.create')" size="sm">
    <form id="create-collection" class="space-y-4" @submit.prevent="submit">
      <Field :label="t('common.name')" for="col-name">
        <Input id="col-name" v-model="name" required maxlength="255" autocomplete="off" />
      </Field>
      <Field :label="t('collection.currency')" for="col-currency">
        <CurrencySelect id="col-currency" v-model="currency" />
      </Field>
    </form>
    <template #footer>
      <Button variant="secondary" @click="close()">
        {{ t('common.cancel') }}
      </Button>
      <Button type="submit" form="create-collection" :disabled="busy || !name.trim()">
        {{ t('common.create') }}
      </Button>
    </template>
  </Dialog>
</template>
