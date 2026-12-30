<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { isExternalLinkUrl, MAX_EXTERNAL_URL_LENGTH } from '../../../domain/attachments'
import { useDialog } from '../../composables/use-dialogs'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Field } from '../ui/field'
import { Input } from '../ui/input'
import { Select } from '../ui/select'

/**
 * Añade un enlace externo como adjunto (mime link/url): manual en la web
 * del fabricante, garantía, ticket online… Solo se guarda la URL; el backup
 * no incluye el contenido de la página.
 */
const { t } = useI18n()
const { open, params, close } = useDialog('attachment-link')
const form = ref({ title: '', url: '', type: 'manual' })
watch(open, (v) => {
  if (v) form.value = { title: '', url: '', type: params.value?.type ?? 'manual' }
})
// Sin "photo": un enlace no es una imagen que la galería pueda mostrar.
const KINDS = ['manual', 'warranty', 'receipt', 'attachment']
const valid = computed(() => isExternalLinkUrl(form.value.url))

function submit() {
  if (!valid.value) return
  close({ title: form.value.title.trim(), url: form.value.url.trim(), type: form.value.type })
}
</script>

<template>
  <Dialog v-model:open="open" :title="t('attachments.addLink')" size="sm">
    <form id="att-link-form" class="space-y-4" @submit.prevent="submit">
      <Field :label="t('attachments.linkUrl')" for="att-link-url" :hint="t('attachments.linkHint')">
        <Input id="att-link-url" v-model="form.url" type="url" inputmode="url" required :maxlength="MAX_EXTERNAL_URL_LENGTH" placeholder="https://" />
      </Field>
      <Field :label="t('common.title')" for="att-link-title">
        <Input id="att-link-title" v-model="form.title" maxlength="255" />
      </Field>
      <Field :label="t('attachments.kind')" for="att-link-kind">
        <Select id="att-link-kind" v-model="form.type" :options="KINDS.map(k => ({ value: k, label: t(`attachments.kinds.${k}`) }))" />
      </Field>
    </form>
    <template #footer>
      <Button variant="secondary" @click="close()">
        {{ t('common.cancel') }}
      </Button>
      <Button type="submit" form="att-link-form" :disabled="!valid">
        {{ t('common.add') }}
      </Button>
    </template>
  </Dialog>
</template>
