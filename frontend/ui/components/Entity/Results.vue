<script setup lang="ts">
import { Copy, Download, LayoutGrid, MapPin, Printer, Rows3, Tags, Trash2, Wrench, X } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { EntitySummaryResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { usePreferences } from '../../../application/composables/use-view-preferences-sync'
import { useEntityTypeStore } from '../../../application/stores/entity-type-store'
import { useLocationStore } from '../../../application/stores/location-store'
import { useTagStore } from '../../../application/stores/tag-store'
import { anyTags, commonTags, planTagChanges, runSequentially, type BulkProgress } from '../../../domain/bulk'
import type { PageSize } from '../../../domain/preferences'
import { orderedColumns, toCsv, toJson, visibleColumns, type EntityColumn } from '../../../domain/table'
import { openDialog } from '../../composables/use-dialogs'
import { downloadBlob, notifySuccess } from '../../lib/notify'
import { Button } from '../ui/button'
import { Pagination } from '../ui/pagination'
import EntityCard from './Card.vue'
import EntityTable from './Table.vue'

/**
 * Resultados de entidades en tarjetas o tabla (preferencia del dispositivo)
 * con selección y acciones masivas (sección 5.4.2). Las escrituras masivas
 * se ejecutan en serie para no bloquear SQLite.
 */
const props = withDefaults(defineProps<{
  items: readonly EntitySummaryResponse[]
  total?: number
  selectable?: boolean
  fixedColumns?: readonly EntityColumn[]
  view?: 'card' | 'table'
  paginate?: boolean
  orderBy?: string
  orderDirection?: 'asc' | 'desc'
}>(), { total: 0, selectable: true, fixedColumns: undefined, view: undefined, paginate: true, orderBy: undefined, orderDirection: 'asc' })
const page = defineModel<number>('page', { default: 1 })
const size = defineModel<PageSize>('size', { default: 24 })
const emit = defineEmits<{ changed: [], sort: [field: string] }>()

const { t } = useI18n()
const api = useUserApi()
const prefs = usePreferences()
const tagStore = useTagStore()
const types = useEntityTypeStore()
const locations = useLocationStore()
const selected = ref<string[]>([])
const progress = ref<BulkProgress | null>(null)

const mode = computed(() => props.view ?? prefs.value.itemDisplayView)
const chosen = computed(() => props.items.filter(i => selected.value.includes(i.id)))
watch(() => props.items, (items) => {
  selected.value = selected.value.filter(id => items.some(i => i.id === id))
})

async function run(label: string, task: (e: EntitySummaryResponse) => Promise<unknown>, list = chosen.value) {
  progress.value = { done: 0, failed: [], total: list.length }
  const res = await runSequentially(list, e => e.name, task, (p) => { progress.value = p })
  progress.value = null
  if (res.failed.length) notifySuccess(t('bulk.partial', { ok: res.total - res.failed.length, failed: res.failed.length }))
  else notifySuccess(t('bulk.done', { action: label, count: res.total }))
  selected.value = []
  emit('changed')
}

async function bulkMove() {
  const r = await openDialog('bulk-move', { count: chosen.value.length })
  if (r) await run(t('bulk.move'), e => api.items.patch(e.id, { parentId: r.locationId }), chosen.value.filter(e => e.id !== r.locationId))
}

async function bulkTags() {
  const r = await openDialog('bulk-tags', { common: commonTags(chosen.value), any: anyTags(chosen.value) })
  if (!r) return
  const changes = planTagChanges(chosen.value, r.add, r.remove)
  const byId = new Map(changes.map(c => [c.id, c.tagIds]))
  await run(t('bulk.tags'), e => api.items.patch(e.id, { tagIds: byId.get(e.id)! }), chosen.value.filter(e => byId.has(e.id)))
}

async function bulkMaintenance() {
  const r = await openDialog('bulk-maintenance', { count: chosen.value.length })
  if (r) await run(t('nav.maintenance'), e => api.items.createMaintenance(e.id, r))
}

async function bulkDuplicate() {
  const d = prefs.value.duplicate
  await run(t('entity.duplicate'), e => api.items.duplicate(e.id, d))
}

async function bulkDelete() {
  const ok = await openDialog('confirm', {
    title: t('bulk.deleteTitle', { count: chosen.value.length }), message: t('bulk.deleteMessage'), destructive: true, confirm: t('common.delete'),
  })
  if (ok) await run(t('common.delete'), e => api.items.delete(e.id))
}

/** Exporta solo las columnas visibles de las filas seleccionadas. */
async function bulkExport() {
  const r = await openDialog('bulk-export', { count: chosen.value.length })
  if (!r) return
  const cols = visibleColumns(orderedColumns(prefs.value.tableColumnOrder), prefs.value.tableHiddenColumns, props.fixedColumns)
  const rows = chosen.value.map(e => ({
    name: e.name, assetId: e.assetId, quantity: e.quantity, purchasePrice: e.purchasePrice, insured: e.insured, archived: e.archived,
    createdAt: e.createdAt, updatedAt: e.updatedAt,
    location: e.effectiveLocationId ? locations.byId.get(e.effectiveLocationId)?.path.join(' > ') ?? '' : '',
    type: types.byId.get(e.entityTypeId)?.name ?? '',
    tags: e.tagIds.map(id => tagStore.byId.get(id)?.name ?? '').filter(Boolean),
  }) as Record<string, unknown>)
  const headers = Object.fromEntries(cols.map(c => [c, t(`table.columns.${c}`)]))
  const blob = r.format === 'csv'
    ? new Blob([toCsv(cols, rows, headers)], { type: 'text/csv;charset=utf-8' })
    : new Blob([toJson(cols, rows)], { type: 'application/json' })
  downloadBlob(blob, `bravohome-selection.${r.format}`)
}

function printLabels() {
  const kinds = new Set(chosen.value.map(e => e.isLocation))
  void openDialog('print-label', { entityIds: chosen.value.map(e => e.id), kind: kinds.has(true) && !kinds.has(false) ? 'location' : 'item' })
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <slot name="toolbar" />
      <div v-if="!view" class="glass-thin ml-auto inline-flex rounded-full p-1" role="group" :aria-label="t('table.view')">
        <button
          type="button"
          class="liquid-glass-pill grid size-9 place-items-center"
          :class="mode === 'card' ? 'glass-selected text-primary' : ''"
          :aria-pressed="mode === 'card'"
          :aria-label="t('table.cards')"
          @click="prefs.itemDisplayView = 'card'"
        >
          <LayoutGrid class="size-4" aria-hidden="true" />
        </button>
        <button
          type="button"
          class="liquid-glass-pill grid size-9 place-items-center"
          :class="mode === 'table' ? 'glass-selected text-primary' : ''"
          :aria-pressed="mode === 'table'"
          :aria-label="t('table.table')"
          @click="prefs.itemDisplayView = 'table'"
        >
          <Rows3 class="size-4" aria-hidden="true" />
        </button>
      </div>
    </div>

    <ul v-if="mode === 'card'" class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
      <li v-for="e in items" :key="e.id">
        <EntityCard
          :entity="e"
          :selectable="selectable"
          :selected="selected.includes(e.id)"
          @update:selected="(v: boolean) => (selected = v ? [...selected, e.id] : selected.filter(x => x !== e.id))"
        />
      </li>
      <li v-if="items.length === 0" class="vibrancy col-span-full py-12 text-center">
        <slot name="empty">
          {{ t('common.noResults') }}
        </slot>
      </li>
    </ul>
    <EntityTable
      v-else
      v-model:selected="selected"
      :items="items"
      :fixed-columns="fixedColumns"
      :selectable="selectable"
      :order-by="orderBy"
      :order-direction="orderDirection"
      @sort="f => emit('sort', f)"
    />

    <Pagination v-if="paginate" v-model:page="page" v-model:size="size" :total="total" />

    <!-- Barra de acciones masivas -->
    <Transition enter-from-class="translate-y-6 opacity-0" leave-to-class="translate-y-6 opacity-0" enter-active-class="transition duration-spring ease-spring" leave-active-class="transition duration-200">
      <div
        v-if="selected.length > 0"
        class="glass fixed inset-x-3 bottom-24 z-40 mx-auto flex max-w-3xl flex-wrap items-center gap-1 rounded-[28px] p-2 md:bottom-6"
        role="toolbar"
        :aria-label="t('bulk.toolbar')"
      >
        <span class="px-3 text-sm font-medium" aria-live="polite">
          {{ progress ? t('bulk.progress', { done: progress.done, total: progress.total }) : t('bulk.selected', { count: selected.length }) }}
        </span>
        <div class="ml-auto flex flex-wrap gap-1">
          <Button variant="ghost" size="sm" :disabled="!!progress" @click="bulkMove">
            <MapPin aria-hidden="true" /> <span class="hidden sm:inline">{{ t('bulk.move') }}</span>
          </Button>
          <Button variant="ghost" size="sm" :disabled="!!progress" @click="bulkTags">
            <Tags aria-hidden="true" /> <span class="hidden sm:inline">{{ t('bulk.tags') }}</span>
          </Button>
          <Button variant="ghost" size="sm" :disabled="!!progress" @click="bulkMaintenance">
            <Wrench aria-hidden="true" /> <span class="hidden sm:inline">{{ t('nav.maintenance') }}</span>
          </Button>
          <Button variant="ghost" size="sm" :disabled="!!progress" @click="bulkDuplicate">
            <Copy aria-hidden="true" /> <span class="hidden sm:inline">{{ t('entity.duplicate') }}</span>
          </Button>
          <Button variant="ghost" size="sm" :disabled="!!progress" @click="printLabels">
            <Printer aria-hidden="true" /> <span class="hidden sm:inline">{{ t('labels.print') }}</span>
          </Button>
          <Button variant="ghost" size="sm" :disabled="!!progress" @click="bulkExport">
            <Download aria-hidden="true" /> <span class="hidden sm:inline">{{ t('common.export') }}</span>
          </Button>
          <Button variant="ghost" size="sm" class="text-destructive" :disabled="!!progress" @click="bulkDelete">
            <Trash2 aria-hidden="true" /> <span class="hidden sm:inline">{{ t('common.delete') }}</span>
          </Button>
          <Button variant="ghost" size="icon" :aria-label="t('bulk.clear')" @click="selected = []">
            <X aria-hidden="true" />
          </Button>
        </div>
      </div>
    </Transition>
  </div>
</template>
