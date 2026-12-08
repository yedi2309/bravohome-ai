<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDialog } from '../../composables/use-dialogs'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Field } from '../ui/field'
import { Input } from '../ui/input'
import { Textarea } from '../ui/textarea'

/**
 * Entrada de mantenimiento (estados 3): con fecha programada y sin fecha de
 * realización queda "programada"; con fecha de realización, "completada".
 * Sirve para crear, editar y crear en bloque.
 */
const props = defineProps<{ id: 'create-maintenance' | 'edit-maintenance' | 'bulk-maintenance' }>()
const { t } = useI18n()
const dialog = useDialog(props.id)
const { open } = dialog
const today = () => new Date().toISOString().slice(0, 10)
const form = ref({ name: '', description: '', cost: 0, scheduledDate: '', completedDate: '' })

watch(open, (v) => {
  if (!v) return
  const p = dialog.params.value as { name?: string, description?: string, cost?: number, scheduledDate?: string, completedDate?: string } | undefined
  form.value = {
    name: p?.name ?? '', description: p?.description ?? '', cost: p?.cost ?? 0,
    scheduledDate: (p?.scheduledDate ?? '').slice(0, 10), completedDate: props.id === 'edit-maintenance' ? (p?.completedDate ?? '').slice(0, 10) : today(),
  }
})
const valid = computed(() => form.value.name.trim() !== '' && (form.value.scheduledDate !== '' || form.value.completedDate !== ''))
const title = computed(() => ({
  'create-maintenance': t('maintenance.create'),
  'edit-maintenance': t('maintenance.edit'),
  'bulk-maintenance': t('bulk.maintenanceTitle', { count: (dialog.params.value as { count?: number } | undefined)?.count ?? 0 }),
}[props.id]))

function submit() {
  if (valid.value) dialog.close({ ...form.value, name: form.value.name.trim(), cost: Number(form.value.cost) || 0 })
}
</script>

<template>
  <Dialog v-model:open="open" :title="title" size="md">
    <form :id="`${id}-form`" class="grid gap-4 sm:grid-cols-2" @submit.prevent="submit">
      <Field :label="t('common.name')" :for="`${id}-name`" class="sm:col-span-2">
        <Input :id="`${id}-name`" v-model="form.name" required maxlength="255" />
      </Field>
      <Field :label="t('maintenance.scheduled')" :for="`${id}-sched`">
        <Input :id="`${id}-sched`" v-model="form.scheduledDate" type="date" />
      </Field>
      <Field :label="t('maintenance.completed')" :for="`${id}-done`" :hint="t('maintenance.completedHint')">
        <Input :id="`${id}-done`" v-model="form.completedDate" type="date" />
      </Field>
      <Field :label="t('maintenance.cost')" :for="`${id}-cost`">
        <Input :id="`${id}-cost`" v-model.number="form.cost" type="number" min="0" step="0.01" />
      </Field>
      <Field :label="t('common.description')" :for="`${id}-desc`" class="sm:col-span-2">
        <Textarea :id="`${id}-desc`" v-model="form.description" :rows="3" maxlength="2500" />
      </Field>
    </form>
    <template #footer>
      <Button variant="secondary" @click="dialog.close()">
        {{ t('common.cancel') }}
      </Button>
      <Button type="submit" :form="`${id}-form`" :disabled="!valid">
        {{ t('common.save') }}
      </Button>
    </template>
  </Dialog>
</template>
