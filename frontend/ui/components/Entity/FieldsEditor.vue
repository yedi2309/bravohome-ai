<script setup lang="ts">
import { Plus, Trash2 } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import type { FieldRequest } from '../../../adapters/api/types/data-contracts'
import { Button } from '../ui/button'
import { Input } from '../ui/input'
import { Select } from '../ui/select'
import { Switch } from '../ui/switch'

/** Editor de campos personalizados (texto, número, booleano, fecha). */
const model = defineModel<FieldRequest[]>({ default: () => [] })
const { t } = useI18n()
const TYPES = ['text', 'number', 'boolean', 'time'] as const

function add() {
  model.value = [...model.value, { name: '', type: 'text', textValue: '' }]
}
function remove(i: number) {
  model.value = model.value.filter((_, k) => k !== i)
}
</script>

<template>
  <div class="space-y-2">
    <div v-for="(f, i) in model" :key="i" class="glass-thin grid gap-2 rounded-2xl p-2 sm:grid-cols-[10rem_8rem_1fr_auto]">
      <Input v-model="f.name" :placeholder="t('fields.name')" :aria-label="t('fields.name')" maxlength="255" />
      <Select v-model="f.type" :options="TYPES.map(x => ({ value: x, label: t(`fields.types.${x}`) }))" :aria-label="t('fields.type')" />
      <Input v-if="f.type === 'text'" v-model="f.textValue" :aria-label="t('fields.value')" maxlength="1000" />
      <Input v-else-if="f.type === 'number'" v-model.number="f.numberValue" type="number" step="any" :aria-label="t('fields.value')" />
      <Input v-else-if="f.type === 'time'" :model-value="(f.timeValue ?? '').slice(0, 10)" type="date" :aria-label="t('fields.value')" @update:model-value="v => (f.timeValue = v ? String(v) : null)" />
      <div v-else class="flex items-center px-2">
        <Switch v-model="f.booleanValue" :label="t('fields.value')" />
      </div>
      <Button variant="ghost" size="icon" class="text-destructive" :aria-label="t('common.delete')" @click="remove(i)">
        <Trash2 aria-hidden="true" />
      </Button>
    </div>
    <Button variant="glass" size="sm" @click="add">
      <Plus aria-hidden="true" /> {{ t('fields.add') }}
    </Button>
  </div>
</template>
