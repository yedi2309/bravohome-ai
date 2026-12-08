<script setup lang="ts">
import { CalendarClock, CheckCircle2, Pencil, Trash2 } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import type { MaintenanceResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { openDialog } from '../../composables/use-dialogs'
import { useFormat } from '../../lib/format'
import { notifyError } from '../../lib/notify'
import { Badge } from '../ui/badge'
import { Button } from '../ui/button'

/** Lista de mantenimientos: completar, editar y eliminar. */
defineProps<{ entries: readonly MaintenanceResponse[], showEntity?: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const api = useUserApi()
const { money, date } = useFormat()
const today = () => new Date().toISOString().slice(0, 10)

const body = (m: MaintenanceResponse) => ({
  name: m.name, description: m.description, cost: m.cost, scheduledDate: m.scheduledDate.slice(0, 10), completedDate: m.completedDate.slice(0, 10),
})

async function complete(m: MaintenanceResponse) {
  try {
    await api.maintenance.update(m.id, { ...body(m), completedDate: today() })
    emit('changed')
  }
  catch (err) {
    notifyError(t, err)
  }
}

async function edit(m: MaintenanceResponse) {
  const r = await openDialog('edit-maintenance', { id: m.id, entityId: m.entityId, ...body(m) })
  if (!r) return
  try {
    await api.maintenance.update(m.id, r)
    emit('changed')
  }
  catch (err) {
    notifyError(t, err)
  }
}

async function remove(m: MaintenanceResponse) {
  const ok = await openDialog('confirm', { title: t('maintenance.deleteTitle'), message: m.name, destructive: true, confirm: t('common.delete') })
  if (!ok) return
  try {
    await api.maintenance.delete(m.id)
    emit('changed')
  }
  catch (err) {
    notifyError(t, err)
  }
}
</script>

<template>
  <ul class="space-y-2">
    <li v-for="m in entries" :key="m.id" class="liquid-glass-surface flex flex-wrap items-center gap-3 p-4">
      <span class="glass-icon size-10">
        <CheckCircle2 v-if="m.status === 'completed'" class="size-5" aria-hidden="true" />
        <CalendarClock v-else class="size-5" aria-hidden="true" />
      </span>
      <div class="min-w-0 flex-1">
        <p class="font-medium">
          {{ m.name }}
          <Badge :variant="m.status === 'completed' ? 'glass' : 'default'" class="ml-1 align-middle">
            {{ t(`maintenance.status.${m.status === 'completed' ? 'completed' : 'scheduled'}`) }}
          </Badge>
        </p>
        <p class="vibrancy text-xs">
          <NuxtLink v-if="showEntity" :to="`/item/${m.entityId}`" class="hover:underline">
            {{ m.entityName }} ·
          </NuxtLink>
          {{ m.status === 'completed' ? date(m.completedDate) : date(m.scheduledDate) }}
          <template v-if="m.cost">
            · {{ money(m.cost) }}
          </template>
        </p>
        <p v-if="m.description" class="mt-1 whitespace-pre-line text-sm">
          {{ m.description }}
        </p>
      </div>
      <div class="flex gap-1">
        <Button v-if="m.status !== 'completed'" variant="glass" size="sm" @click="complete(m)">
          <CheckCircle2 aria-hidden="true" /> {{ t('maintenance.complete') }}
        </Button>
        <Button variant="ghost" size="icon" :aria-label="t('common.edit')" @click="edit(m)">
          <Pencil aria-hidden="true" />
        </Button>
        <Button variant="ghost" size="icon" class="text-destructive" :aria-label="t('common.delete')" @click="remove(m)">
          <Trash2 aria-hidden="true" />
        </Button>
      </div>
    </li>
    <li v-if="entries.length === 0" class="vibrancy py-8 text-center text-sm">
      {{ t('maintenance.none') }}
    </li>
  </ul>
</template>
