<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDialog } from '../../composables/use-dialogs'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Field } from '../ui/field'
import { Input } from '../ui/input'
import { Select } from '../ui/select'
import { Switch } from '../ui/switch'

const { t } = useI18n()
const { open, params, close } = useDialog('attachment-edit')
const form = ref({ title: '', type: 'attachment', primary: false })
watch(open, (v) => {
  if (v && params.value) form.value = { title: params.value.title, type: params.value.type, primary: params.value.primary }
})
const KINDS = ['photo', 'manual', 'warranty', 'receipt', 'attachment']
</script>

<template>
  <Dialog v-model:open="open" :title="t('attachments.edit')" size="sm">
    <form id="att-form" class="space-y-4" @submit.prevent="close(form)">
      <Field :label="t('common.title')" for="att-title">
        <Input id="att-title" v-model="form.title" maxlength="255" />
      </Field>
      <Field :label="t('attachments.kind')" for="att-kind">
        <Select id="att-kind" v-model="form.type" :options="KINDS.map(k => ({ value: k, label: t(`attachments.kinds.${k}`) }))" />
      </Field>
      <label v-if="params?.isPhoto && form.type === 'photo'" class="flex items-center justify-between text-sm font-medium">
        {{ t('photos.primary') }} <Switch v-model="form.primary" />
      </label>
    </form>
    <template #footer>
      <Button variant="secondary" @click="close()">
        {{ t('common.cancel') }}
      </Button>
      <Button type="submit" form="att-form">
        {{ t('common.save') }}
      </Button>
    </template>
  </Dialog>
</template>
