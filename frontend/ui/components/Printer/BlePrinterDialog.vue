<script setup lang="ts">
import { Bluetooth, BatteryMedium, Loader2, Printer } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSupvanPrinter } from '../../../adapters/composables/use-supvan-printer'
import { usePreferences } from '../../../application/composables/use-view-preferences-sync'
import { useDialog } from '../../composables/use-dialogs'
import { notifyError, notifySuccess } from '../../lib/notify'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import PrinterSettingsForm from './SettingsForm.vue'

/**
 * Impresión térmica Bluetooth (Supvan T50M Pro). Conecta por Web Bluetooth,
 * muestra batería y cinta, y envía la etiqueta PNG del servidor.
 */
const { t } = useI18n()
const { open, params, close } = useDialog('ble-printer')
const printer = useSupvanPrinter()
const prefs = usePreferences()
const busy = ref(false)
const connected = computed(() => printer.state.value === 'ready' || printer.state.value === 'printing')

async function connect() {
  try {
    await printer.connect()
  }
  catch (err) {
    if ((err as Error).name !== 'NotFoundError') notifyError(t, err)
  }
}

async function print() {
  if (!params.value?.imageUrl) return
  busy.value = true
  try {
    await printer.printImage(params.value.imageUrl, prefs.value.printer)
    notifySuccess(t('printer.printed'))
    close()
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
  <Dialog v-model:open="open" :title="t('printer.title')" :description="t('printer.model')" size="md">
    <div class="space-y-4">
      <p v-if="!printer.supported" class="glass-thin rounded-3xl p-4 text-sm" role="alert">
        {{ t('printer.unsupported') }}
      </p>
      <div v-else class="glass-thin flex items-center gap-3 rounded-3xl p-4">
        <Bluetooth class="size-5" :class="connected ? 'text-primary' : 'opacity-60'" aria-hidden="true" />
        <div class="min-w-0 flex-1 text-sm">
          <p class="font-medium">
            {{ connected ? (printer.device.value?.name ?? 'Supvan') : t('printer.disconnected') }}
          </p>
          <p v-if="printer.status.value" class="vibrancy flex items-center gap-2 text-xs">
            <BatteryMedium class="size-3.5" aria-hidden="true" /> {{ printer.status.value.battery }}%
            · {{ t('printer.tape', { mm: printer.status.value.tapeWidthMm }) }}
          </p>
        </div>
        <Button v-if="!connected" variant="glass" size="sm" :disabled="printer.state.value === 'connecting'" @click="connect">
          {{ t('printer.connect') }}
        </Button>
        <Button v-else variant="ghost" size="sm" @click="printer.disconnect()">
          {{ t('printer.disconnect') }}
        </Button>
      </div>
      <img v-if="params?.imageUrl" :src="params.imageUrl" :alt="t('printer.preview')" class="mx-auto max-h-48 rounded-2xl bg-white p-2">
      <PrinterSettingsForm />
    </div>
    <template #footer>
      <Button variant="secondary" @click="close()">
        {{ t('common.close') }}
      </Button>
      <Button v-if="params?.imageUrl" :disabled="!connected || busy" @click="print">
        <Loader2 v-if="busy" class="animate-spin" aria-hidden="true" />
        <Printer v-else aria-hidden="true" />
        {{ t('printer.print') }}
      </Button>
    </template>
  </Dialog>
</template>
