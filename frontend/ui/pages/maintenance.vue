<script setup lang="ts">
import { ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta } from '#imports'
import type { MaintenanceStatus } from '../../adapters/api/classes/maintenance'
import type { MaintenanceResponse } from '../../adapters/api/types/data-contracts'
import { useUserApi } from '../../adapters/composables/use-user-api'
import PageHeader from '../components/App/PageHeader.vue'
import StatCard from '../components/App/StatCard.vue'
import MaintenanceList from '../components/Maintenance/List.vue'
import { useLiveReload } from '../composables/use-live-reload'
import { useFormat } from '../lib/format'

/** Mantenimiento de toda la colección (programado y completado). */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const api = useUserApi()
const { money, number } = useFormat()
const status = ref<MaintenanceStatus>('scheduled')
const entries = shallowRef<MaintenanceResponse[]>([])

async function load() {
  entries.value = await api.maintenance.list(status.value).catch(() => [])
}
useLiveReload(['entity.mutation'], load)
watch(status, () => void load())
</script>

<template>
  <div class="space-y-6">
    <PageHeader :title="t('nav.maintenance')" :subtitle="t('maintenance.subtitle')" />
    <div class="grid grid-cols-2 gap-3">
      <StatCard :label="t('maintenance.count')" :value="number(entries.length)" />
      <StatCard :label="t('maintenance.cost')" :value="money(entries.reduce((s, m) => s + m.cost, 0))" />
    </div>
    <div class="glass-thin inline-flex rounded-full p-1" role="tablist">
      <button
        v-for="s in (['scheduled', 'completed', 'both'] as const)"
        :key="s"
        type="button"
        role="tab"
        :aria-selected="status === s"
        class="liquid-glass-pill px-4 py-2 text-sm font-medium"
        :class="status === s ? 'glass-selected text-primary' : ''"
        @click="status = s"
      >
        {{ t(`maintenance.filter.${s}`) }}
      </button>
    </div>
    <MaintenanceList :entries="entries" show-entity @changed="load" />
  </div>
</template>
