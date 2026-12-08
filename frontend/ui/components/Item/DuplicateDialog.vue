<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePreferences } from '../../../application/composables/use-view-preferences-sync'
import { useDialog } from '../../composables/use-dialogs'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Field } from '../ui/field'
import { Input } from '../ui/input'
import { Switch } from '../ui/switch'

/** Opciones temporales de duplicado (Shift + clic en "Duplicar"). */
const { t } = useI18n()
const prefs = usePreferences()
const { open, params, close } = useDialog('duplicate-options')
const form = ref({ ...prefs.value.duplicate, remember: false })
watch(open, (v) => {
  if (v) form.value = { ...prefs.value.duplicate, remember: false }
})
</script>

<template>
  <Dialog v-model:open="open" :title="t('entity.duplicateOptions')" :description="params?.name" size="sm">
    <form id="dup-form" class="space-y-3" @submit.prevent="close(form)">
      <label class="flex items-center justify-between text-sm">{{ t('duplicate.attachments') }} <Switch v-model="form.copyAttachments" /></label>
      <label class="flex items-center justify-between text-sm">{{ t('duplicate.fields') }} <Switch v-model="form.copyCustomFields" /></label>
      <label class="flex items-center justify-between text-sm">{{ t('duplicate.maintenance') }} <Switch v-model="form.copyMaintenance" /></label>
      <Field :label="t('duplicate.prefix')" for="dup-prefix">
        <Input id="dup-prefix" v-model="form.copyPrefix" maxlength="100" />
      </Field>
      <label class="flex items-center justify-between text-sm">{{ t('duplicate.remember') }} <Switch v-model="form.remember" /></label>
    </form>
    <template #footer>
      <Button variant="secondary" @click="close()">
        {{ t('common.cancel') }}
      </Button>
      <Button type="submit" form="dup-form">
        {{ t('entity.duplicate') }}
      </Button>
    </template>
  </Dialog>
</template>
