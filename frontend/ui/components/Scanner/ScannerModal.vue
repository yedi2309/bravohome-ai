<script setup lang="ts">
import { Camera, Keyboard, View } from 'lucide-vue-next'
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { navigateTo } from '#imports'
import { useBarcodeScanner } from '../../../adapters/composables/use-barcode-scanner'
import { classifyScan } from '../../../domain/scan'
import { openDialog, useDialog } from '../../composables/use-dialogs'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Select } from '../ui/select'

/**
 * Escáner modal (sección 5.4.4). En modo `navigate` abre las URLs internas
 * de BravoHome y busca el producto de un EAN-13/UPC; en modo `barcode`
 * devuelve el texto leído a quien lo abrió (p. ej. el modal de creación).
 */
const { t } = useI18n()
const { open, params, close } = useDialog('scanner')
const scanner = useBarcodeScanner()
const video = ref<HTMLVideoElement | null>(null)
const last = ref('')

const deviceOptions = computed(() => scanner.devices.value.map((d, i) => ({ value: d.deviceId, label: d.label || t('scanner.camera', { n: i + 1 }) })))
const device = computed({
  get: () => scanner.deviceId.value ?? scanner.devices.value[0]?.deviceId ?? '',
  set: (id: string) => {
    scanner.selectDevice(id)
    void restart()
  },
})

async function restart() {
  await nextTick()
  if (video.value) await scanner.start(video.value, onHit)
}

function onHit(hit: { text: string, format: string }) {
  if (hit.text === last.value) return
  last.value = hit.text
  navigator.vibrate?.(40)
  if (params.value?.mode === 'barcode') {
    close({ text: hit.text, format: hit.format })
    return
  }
  const r = classifyScan(hit.text, location.origin, hit.format)
  close({ text: hit.text, format: hit.format })
  if (r.kind === 'route') void navigateTo(r.path)
  else if (r.kind === 'product') void openDialog('product-results', { barcode: r.code })
  else void navigateTo({ path: '/search', query: { q: r.text } })
}

watch(open, (v) => {
  last.value = ''
  if (v) void restart()
  else scanner.stop()
})
onBeforeUnmount(() => scanner.stop())

function manual() {
  close()
  void openDialog('barcode-entry')
}
</script>

<template>
  <Dialog v-model:open="open" :title="t('scanner.title')" :description="t('scanner.help')" size="md">
    <div class="space-y-3">
      <div class="relative aspect-[4/3] overflow-hidden rounded-3xl bg-black">
        <video ref="video" class="size-full object-cover" muted playsinline autoplay />
        <div class="pointer-events-none absolute inset-[18%] rounded-3xl border-2 border-white/70 shadow-[0_0_0_9999px_rgba(0,0,0,0.25)]" aria-hidden="true" />
        <p v-if="scanner.error.value" class="absolute inset-0 grid place-items-center bg-black/70 p-6 text-center text-sm text-white" role="alert">
          {{ t(`scanner.errors.${scanner.error.value}`) }}
        </p>
      </div>
      <Select v-if="deviceOptions.length > 1" v-model="device" :options="deviceOptions" :aria-label="t('scanner.chooseCamera')" />
    </div>
    <template #footer>
      <Button variant="glass" @click="manual">
        <Keyboard aria-hidden="true" /> {{ t('scanner.manual') }}
      </Button>
      <Button variant="glass" @click="close(); navigateTo('/scanner-ar')">
        <View aria-hidden="true" /> {{ t('scanner.ar') }}
      </Button>
      <Button variant="secondary" @click="close()">
        <Camera aria-hidden="true" /> {{ t('common.close') }}
      </Button>
    </template>
  </Dialog>
</template>
