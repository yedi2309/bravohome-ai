<script setup lang="ts">
import { Bluetooth, Download, Printer } from 'lucide-vue-next'
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { LabelTemplateResponse } from '../../../adapters/api/types/data-contracts'
import { useSession } from '../../../adapters/composables/use-session'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { clampCopies } from '../../../domain/labels'
import { openDialog, useDialog } from '../../composables/use-dialogs'
import { downloadBlob, notifyError, notifySuccess } from '../../lib/notify'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Field } from '../ui/field'
import { Input } from '../ui/input'
import { Select } from '../ui/select'

/**
 * Imprimir etiquetas de una o varias entidades con una plantilla: descarga
 * PDF/PNG, impresión en el servidor (si `labelPrinting`) o impresora BLE.
 */
const { t } = useI18n()
const api = useUserApi()
const { status } = useSession()
const { open, params, close } = useDialog('print-label')
const templates = shallowRef<LabelTemplateResponse[]>([])
const templateId = ref<string>('')
const copies = ref(1)
const busy = ref(false)

watch(open, async (v) => {
  if (!v) return
  copies.value = 1
  templates.value = await api.labelTemplates.list().catch(() => [])
  templateId.value = templates.value[0]?.id ?? ''
})
const options = computed(() => templates.value.map(x => ({ value: x.id, label: x.name })))
const ids = computed(() => params.value?.entityIds ?? [])
const isLocation = computed(() => params.value?.kind === 'location')

async function download(format: 'pdf' | 'png') {
  busy.value = true
  try {
    const body = { entityIds: ids.value.flatMap(id => Array<string>(clampCopies(copies.value)).fill(id)), format }
    const blob = isLocation.value ? await api.labelTemplates.renderLocations(templateId.value, body) : await api.labelTemplates.render(templateId.value, body)
    downloadBlob(blob, `labels.${format}`)
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}

async function serverPrint() {
  busy.value = true
  try {
    const body = { items: ids.value.map(entityId => ({ entityId, copies: clampCopies(copies.value) })) }
    if (isLocation.value) await api.labelTemplates.printLocations(templateId.value, body)
    else await api.labelTemplates.print(templateId.value, body)
    notifySuccess(t('labels.sentToPrinter'))
    close()
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}

function ble() {
  const id = ids.value[0]
  if (!id) return
  close()
  void openDialog('ble-printer', { imageUrl: api.labelTemplates.quickLabelUrl(isLocation.value ? 'location' : 'item', id) })
}
</script>

<template>
  <Dialog v-model:open="open" :title="t('labels.printTitle', { count: ids.length })" size="md">
    <div class="space-y-4">
      <Field :label="t('labels.template')" for="pl-template">
        <Select id="pl-template" v-model="templateId" :options="options" :placeholder="t('labels.noTemplates')" />
      </Field>
      <Field :label="t('labels.copies')" for="pl-copies">
        <Input id="pl-copies" v-model.number="copies" type="number" min="1" max="100" />
      </Field>
    </div>
    <template #footer>
      <Button variant="glass" :disabled="ids.length !== 1" @click="ble">
        <Bluetooth aria-hidden="true" /> {{ t('printer.ble') }}
      </Button>
      <Button variant="glass" :disabled="busy || !templateId" @click="download('png')">
        <Download aria-hidden="true" /> PNG
      </Button>
      <Button variant="glass" :disabled="busy || !templateId" @click="download('pdf')">
        <Download aria-hidden="true" /> PDF
      </Button>
      <Button v-if="status?.labelPrinting" :disabled="busy || !templateId" @click="serverPrint">
        <Printer aria-hidden="true" /> {{ t('labels.print') }}
      </Button>
    </template>
  </Dialog>
</template>
