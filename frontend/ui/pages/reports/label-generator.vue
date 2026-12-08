<script setup lang="ts">
import { Download } from 'lucide-vue-next'
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta } from '#imports'
import type { LabelTemplateResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { assetIdRange, formatAssetId } from '../../../domain/asset-id'
import PageHeader from '../../components/App/PageHeader.vue'
import { Button } from '../../components/ui/button'
import { Field } from '../../components/ui/field'
import { Input } from '../../components/ui/input'
import { Select } from '../../components/ui/select'
import { Switch } from '../../components/ui/switch'
import { downloadBlob, notifyError } from '../../lib/notify'

/** Generador de etiquetas por rango de Asset ID (1–1000 por lote) en PDF. */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const api = useUserApi()
const templates = shallowRef<LabelTemplateResponse[]>([])
const templateId = ref('')
const from = ref(1)
const to = ref(30)
const pageSize = ref<'A4' | 'Letter'>('A4')
const skip = ref(0)
const cutGuide = ref(true)
const busy = ref(false)
onMounted(async () => {
  templates.value = await api.labelTemplates.list().catch(() => [])
  templateId.value = templates.value[0]?.id ?? ''
})
const rangeError = computed(() => {
  try {
    return assetIdRange(Number(from.value), Number(to.value)).length > 0 ? null : t('reports.rangeInvalid')
  }
  catch {
    return t('reports.rangeInvalid')
  }
})

async function generate() {
  busy.value = true
  try {
    const blob = await api.labelTemplates.renderAssets(templateId.value, {
      format: 'pdf', from: formatAssetId(Number(from.value)), to: formatAssetId(Number(to.value)), pageSize: pageSize.value,
      skipLabels: skip.value, showCutGuide: cutGuide.value,
    })
    downloadBlob(blob, `asset-labels-${from.value}-${to.value}.pdf`)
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
  <div class="mx-auto max-w-2xl">
    <PageHeader :title="t('nav.labelGenerator')" :subtitle="t('reports.generatorHelp')" />
    <form class="liquid-glass-surface grid gap-4 p-5 sm:grid-cols-2" @submit.prevent="generate">
      <Field :label="t('labels.template')" for="rg-tpl" class="sm:col-span-2">
        <Select id="rg-tpl" v-model="templateId" :options="templates.map(x => ({ value: x.id, label: x.name }))" :placeholder="t('labels.noTemplates')" />
      </Field>
      <Field :label="t('reports.from')" for="rg-from" :error="rangeError">
        <Input id="rg-from" v-model.number="from" type="number" min="1" />
      </Field>
      <Field :label="t('reports.to')" for="rg-to" :hint="`#${formatAssetId(Number(from) || 0)} – #${formatAssetId(Number(to) || 0)}`">
        <Input id="rg-to" v-model.number="to" type="number" min="1" />
      </Field>
      <Field :label="t('labels.pageSize')" for="rg-page">
        <Select id="rg-page" v-model="pageSize" :options="[{ value: 'A4', label: 'A4' }, { value: 'Letter', label: 'Letter' }]" />
      </Field>
      <Field :label="t('labels.skip')" for="rg-skip">
        <Input id="rg-skip" v-model.number="skip" type="number" min="0" max="500" />
      </Field>
      <label class="flex items-center justify-between text-sm font-medium sm:col-span-2">{{ t('labels.cutGuide') }} <Switch v-model="cutGuide" /></label>
      <div class="flex justify-end sm:col-span-2">
        <Button type="submit" :disabled="busy || !templateId || !!rangeError">
          <Download aria-hidden="true" /> {{ t('reports.generate') }}
        </Button>
      </div>
    </form>
  </div>
</template>
