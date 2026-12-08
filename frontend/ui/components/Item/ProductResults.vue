<script setup lang="ts">
import { Loader2, PackageSearch } from 'lucide-vue-next'
import { ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { BarcodeProductResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { isDialogOpen, openDialog, useDialog } from '../../composables/use-dialogs'
import { errorMessage } from '../../lib/notify'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'

/**
 * Resultados de la búsqueda multi-fuente por código de barras. Elegir uno
 * devuelve un borrador; si nadie lo esperaba (escáner global), abre el modal
 * de creación con esos datos. La IA solo propone: nada se guarda aquí.
 */
const { t } = useI18n()
const api = useUserApi()
const { open, params, close } = useDialog('product-results')
const results = shallowRef<BarcodeProductResponse[]>([])
const loading = ref(false)
const error = ref<string | null>(null)

watch(open, async (v) => {
  if (!v || !params.value) return
  loading.value = true
  error.value = null
  results.value = []
  try {
    results.value = await api.products.searchFromBarcode(params.value.barcode)
  }
  catch (err) {
    error.value = errorMessage(t, err)
  }
  finally {
    loading.value = false
  }
})

function choose(r: BarcodeProductResponse | null) {
  const barcode = params.value?.barcode ?? ''
  const draft = r
    ? { name: r.name, description: r.description, manufacturer: r.manufacturer, modelNumber: r.modelNumber, imageBase64: r.imageBase64, barcode }
    : { barcode }
  const standalone = !isDialogOpen('create-item') && !isDialogOpen('barcode-entry')
  close(draft)
  if (standalone) void openDialog('create-item', { draft })
}
</script>

<template>
  <Dialog v-model:open="open" :title="t('barcode.results')" :description="params?.barcode" size="lg">
    <div v-if="loading" class="grid place-items-center py-10">
      <Loader2 class="size-6 animate-spin" aria-hidden="true" />
      <span class="sr-only">{{ t('common.loading') }}</span>
    </div>
    <p v-else-if="error" class="py-6 text-center text-sm text-destructive" role="alert">
      {{ error }}
    </p>
    <div v-else-if="results.length === 0" class="flex flex-col items-center gap-2 py-8 text-center">
      <PackageSearch class="size-8 opacity-60" aria-hidden="true" />
      <p class="vibrancy text-sm">
        {{ t('barcode.noResults') }}
      </p>
    </div>
    <ul v-else class="space-y-2">
      <li v-for="(r, i) in results" :key="i">
        <button type="button" class="glass-thin glass-press flex w-full items-center gap-3 rounded-3xl p-3 text-left" @click="choose(r)">
          <img v-if="r.imageBase64" :src="r.imageBase64.startsWith('data:') ? r.imageBase64 : `data:image/jpeg;base64,${r.imageBase64}`" alt="" class="size-16 shrink-0 rounded-2xl bg-white object-contain">
          <span class="min-w-0 flex-1">
            <span class="block truncate font-medium">{{ r.name || r.barcode }}</span>
            <span class="vibrancy block truncate text-xs">{{ [r.manufacturer, r.modelNumber].filter(Boolean).join(' · ') }}</span>
            <span class="vibrancy block text-[10px] uppercase tracking-wide">{{ r.searchEngine }}</span>
          </span>
        </button>
      </li>
    </ul>
    <template #footer>
      <Button variant="secondary" @click="close()">
        {{ t('common.cancel') }}
      </Button>
      <Button variant="glass" @click="choose(null)">
        {{ t('barcode.useCodeOnly') }}
      </Button>
    </template>
  </Dialog>
</template>
