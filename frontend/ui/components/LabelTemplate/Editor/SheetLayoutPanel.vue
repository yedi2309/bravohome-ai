<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { LabelTemplateRequest, SheetLayoutBody } from '../../../../adapters/api/types/data-contracts'
import { Field } from '../../ui/field'
import { Input } from '../../ui/input'
import { Select } from '../../ui/select'
import { Switch } from '../../ui/switch'

/**
 * Panel de hoja (`SheetLayoutPanel`): página, filas/columnas, márgenes,
 * separaciones y calibración X/Y (mm) para hojas de etiquetas adhesivas.
 */
const model = defineModel<LabelTemplateRequest>({ required: true })
const { t } = useI18n()
const enabled = computed({
  get: () => model.value.sheetLayout != null,
  set: (v: boolean) => {
    model.value.sheetLayout = v ? { pageSize: 'A4', columns: 3, rows: 8, marginLeft: 7, marginTop: 13, gutterX: 2.5, gutterY: 0, showCutGuide: false } : null
  },
})
const sheet = computed(() => model.value.sheetLayout as SheetLayoutBody)
</script>

<template>
  <div class="space-y-4">
    <div class="grid grid-cols-2 gap-3">
      <Field :label="t('labels.offsetX')" for="sl-ox">
        <Input id="sl-ox" v-model.number="model.offsetX" type="number" step="0.1" />
      </Field>
      <Field :label="t('labels.offsetY')" for="sl-oy">
        <Input id="sl-oy" v-model.number="model.offsetY" type="number" step="0.1" />
      </Field>
    </div>
    <label class="flex items-center justify-between text-sm font-medium">{{ t('labels.sheet') }} <Switch v-model="enabled" /></label>
    <div v-if="enabled && sheet" class="grid grid-cols-2 gap-3">
      <Field :label="t('labels.pageSize')" for="sl-page" class="col-span-2">
        <Select id="sl-page" v-model="sheet.pageSize" :options="(['A4', 'Letter', 'Custom'] as const).map(p => ({ value: p, label: p }))" />
      </Field>
      <template v-if="sheet.pageSize === 'Custom'">
        <Field :label="t('labels.pageWidth')" for="sl-pw">
          <Input id="sl-pw" v-model.number="sheet.pageWidth" type="number" min="1" max="1000" />
        </Field>
        <Field :label="t('labels.pageHeight')" for="sl-ph">
          <Input id="sl-ph" v-model.number="sheet.pageHeight" type="number" min="1" max="1000" />
        </Field>
      </template>
      <Field :label="t('labels.columns')" for="sl-cols">
        <Input id="sl-cols" v-model.number="sheet.columns" type="number" min="1" max="50" />
      </Field>
      <Field :label="t('labels.rows')" for="sl-rows">
        <Input id="sl-rows" v-model.number="sheet.rows" type="number" min="1" max="100" />
      </Field>
      <Field :label="t('labels.marginLeft')" for="sl-ml">
        <Input id="sl-ml" v-model.number="sheet.marginLeft" type="number" step="0.1" min="0" />
      </Field>
      <Field :label="t('labels.marginTop')" for="sl-mt">
        <Input id="sl-mt" v-model.number="sheet.marginTop" type="number" step="0.1" min="0" />
      </Field>
      <Field :label="t('labels.gutterX')" for="sl-gx">
        <Input id="sl-gx" v-model.number="sheet.gutterX" type="number" step="0.1" min="0" />
      </Field>
      <Field :label="t('labels.gutterY')" for="sl-gy">
        <Input id="sl-gy" v-model.number="sheet.gutterY" type="number" step="0.1" min="0" />
      </Field>
      <label class="col-span-2 flex items-center justify-between text-sm font-medium">{{ t('labels.cutGuide') }} <Switch v-model="sheet.showCutGuide" /></label>
    </div>
  </div>
</template>
