<script setup lang="ts" generic="T extends string | number | null">
import { ChevronDown } from 'lucide-vue-next'
import { cn } from '../../../lib/utils'

/**
 * Selector nativo con estilo de cristal: accesible por teclado y con la
 * hoja de selección del sistema en móvil.
 */
export interface SelectOption<V> { value: V, label: string, disabled?: boolean }

const props = defineProps<{
  options: readonly SelectOption<T>[]
  placeholder?: string
  class?: string
  id?: string
  disabled?: boolean
}>()
const model = defineModel<T>()

function onChange(e: Event) {
  const i = (e.target as HTMLSelectElement).selectedIndex - (props.placeholder ? 1 : 0)
  const opt = props.options[i]
  if (opt) model.value = opt.value
}
</script>

<template>
  <div :class="cn('relative', props.class)">
    <select
      :id="id"
      :disabled="disabled"
      class="glass-thin h-11 w-full appearance-none rounded-2xl py-2 pl-4 pr-10 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
      @change="onChange"
    >
      <option v-if="placeholder" value="" disabled :selected="model === null || model === undefined || model === ''">
        {{ placeholder }}
      </option>
      <option v-for="o in options" :key="String(o.value)" :selected="o.value === model" :disabled="o.disabled">
        {{ o.label }}
      </option>
    </select>
    <ChevronDown class="pointer-events-none absolute right-3.5 top-1/2 size-4 -translate-y-1/2 opacity-60" aria-hidden="true" />
  </div>
</template>
