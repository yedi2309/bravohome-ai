<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePreferences } from '../../../application/composables/use-view-preferences-sync'
import { TAPE_WIDTHS, type PrinterSettings } from '../../../domain/preferences'
import { Field } from '../ui/field'
import { Input } from '../ui/input'
import { Select } from '../ui/select'
import { Switch } from '../ui/switch'

/** Ajustes de la impresora BLE (preferencias sincronizadas, también en /profile). */
const { t } = useI18n()
const prefs = usePreferences()
const tape = computed({
  get: () => prefs.value.printer.tapeWidthMm,
  set: (v: PrinterSettings['tapeWidthMm']) => { prefs.value.printer.tapeWidthMm = v },
})
const density = computed({
  get: () => prefs.value.printer.density,
  set: (v: PrinterSettings['density']) => { prefs.value.printer.density = v },
})
const height = computed({
  get: () => prefs.value.printer.heightMm,
  set: (v: number | string) => { prefs.value.printer.heightMm = Math.min(500, Math.max(0, Number(v) || 0)) },
})
</script>

<template>
  <div class="grid gap-4 sm:grid-cols-2">
    <Field :label="t('printer.tapeWidth')" for="pr-tape">
      <Select id="pr-tape" v-model="tape" :options="TAPE_WIDTHS.map(w => ({ value: w, label: `${w} mm` }))" />
    </Field>
    <Field :label="t('printer.height')" for="pr-height" :hint="t('printer.heightHint')">
      <Input id="pr-height" v-model="height" type="number" min="0" max="500" step="1" />
    </Field>
    <Field :label="t('printer.density')" for="pr-density">
      <Select id="pr-density" v-model="density" :options="[1, 2, 3, 4, 5].map(d => ({ value: d as 1 | 2 | 3 | 4 | 5, label: String(d) }))" />
    </Field>
    <div class="flex items-center justify-between gap-3 self-end rounded-2xl px-1 pb-2">
      <label for="pr-cut" class="text-sm font-medium">{{ t('printer.autoCut') }}</label>
      <Switch id="pr-cut" v-model="prefs.printer.autoCut" />
    </div>
  </div>
</template>
