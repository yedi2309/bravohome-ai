<script setup lang="ts">
import { computed, onMounted, shallowRef } from 'vue'
import type { Currency } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { Select } from '../ui/select'

/** Monedas que admite el backend (GET /v1/currencies). */
defineProps<{ id?: string }>()
const model = defineModel<string>({ default: 'EUR' })
const api = useUserApi()
const list = shallowRef<Currency[]>([])
onMounted(async () => {
  try {
    list.value = await api.user.currencies()
  }
  catch {
    list.value = [{ code: 'EUR', name: 'Euro', symbol: '€', decimals: 2 }]
  }
})
const options = computed(() => list.value.map(c => ({ value: c.code, label: `${c.code} — ${c.name}` })))
</script>

<template>
  <Select :id="id" v-model="model" :options="options" />
</template>
