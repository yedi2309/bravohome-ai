<script setup lang="ts">
import { Plus } from 'lucide-vue-next'
import { ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MaintenanceResponse } from '../../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../../adapters/composables/use-user-api'
import MaintenanceList from '../../../components/Maintenance/List.vue'
import { Button } from '../../../components/ui/button'
import { Select } from '../../../components/ui/select'
import { openDialog } from '../../../composables/use-dialogs'
import { useEntityPage } from '../../../composables/use-entity-page'
import { useFormat } from '../../../lib/format'
import { notifyError } from '../../../lib/notify'

const { t } = useI18n()
const api = useUserApi()
const { entity } = useEntityPage()
const { money } = useFormat()
const entries = shallowRef<MaintenanceResponse[]>([])
const status = ref<'both' | 'scheduled' | 'completed'>('both')

async function load() {
  if (!entity.value) return
  entries.value = await api.items.maintenance(entity.value.id, status.value).catch(() => [])
}
watch([() => entity.value?.id, status], () => void load(), { immediate: true })

async function create() {
  if (!entity.value) return
  const r = await openDialog('create-maintenance', { entityIds: [entity.value.id] })
  if (!r) return
  try {
    await api.items.createMaintenance(entity.value.id, r)
    await load()
  }
  catch (err) {
    notifyError(t, err)
  }
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <p class="vibrancy text-sm">
        {{ t('maintenance.totalCost', { cost: money(entries.reduce((s, m) => s + m.cost, 0)) }) }}
      </p>
      <div class="flex gap-2">
        <Select v-model="status" :options="(['both', 'scheduled', 'completed'] as const).map(s => ({ value: s, label: t(`maintenance.filter.${s}`) }))" class="w-40" :aria-label="t('maintenance.filterLabel')" />
        <Button @click="create">
          <Plus aria-hidden="true" /> {{ t('maintenance.create') }}
        </Button>
      </div>
    </div>
    <MaintenanceList :entries="entries" @changed="load" />
  </div>
</template>
