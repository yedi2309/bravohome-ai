<script setup lang="ts">
import {
  FlexRender, getCoreRowModel, getExpandedRowModel, useVueTable, type ColumnDef, type ExpandedState,
} from '@tanstack/vue-table'
import { ArrowDown, ArrowUp, ChevronRight, Columns3, GripVertical } from 'lucide-vue-next'
import { computed, h, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import type { EntitySummaryResponse } from '../../../adapters/api/types/data-contracts'
import { usePreferences } from '../../../application/composables/use-view-preferences-sync'
import { useEntityTypeStore } from '../../../application/stores/entity-type-store'
import { useLocationStore } from '../../../application/stores/location-store'
import { useTagStore } from '../../../application/stores/tag-store'
import { entityPath } from '../../../domain/scan'
import { ENTITY_COLUMNS, orderedColumns, PINNED_COLUMNS, toggleHidden, visibleColumns, type EntityColumn } from '../../../domain/table'
import { move } from '../../../domain/labels'
import { useFormat } from '../../lib/format'
import TagChip from '../Tag/Chip.vue'
import { Checkbox } from '../ui/checkbox'
import { Popover } from '../ui/popover'
import EntityThumb from './Thumb.vue'

/**
 * Vista tabla con TanStack Table (sección 5.4.2): columnas reordenables
 * (arrastrar) y ocultables, persistidas en las preferencias; `fixedColumns`
 * fija las columnas (p. ej. /home); filas expandibles y selección.
 */
const props = defineProps<{
  items: readonly EntitySummaryResponse[]
  fixedColumns?: readonly EntityColumn[]
  selectable?: boolean
  orderBy?: string
  orderDirection?: 'asc' | 'desc'
}>()
const selected = defineModel<string[]>('selected', { default: () => [] })
const emit = defineEmits<{ sort: [field: string] }>()
const { t } = useI18n()
const prefs = usePreferences()
const tags = useTagStore()
const types = useEntityTypeStore()
const locations = useLocationStore()
const { money, date } = useFormat()

const SORTABLE: Record<string, string> = { name: 'name', assetId: 'assetId', createdAt: 'createdAt', updatedAt: 'updatedAt' }

const order = computed(() => orderedColumns(prefs.value.tableColumnOrder))
const shown = computed(() => visibleColumns(order.value, prefs.value.tableHiddenColumns, props.fixedColumns))

function cell(col: EntityColumn, e: EntitySummaryResponse) {
  switch (col) {
    case 'name':
      return h('div', { class: 'flex items-center gap-3 min-w-0' }, [
        h('div', { class: 'size-9 shrink-0 overflow-hidden rounded-xl bg-foreground/5' }, [h(EntityThumb, { entity: e, size: 'sm' })]),
        h(NuxtLink, { to: entityPath(e), class: 'truncate font-medium hover:underline' }, () => e.name),
      ])
    case 'assetId': return h('span', { class: 'font-mono text-xs' }, e.assetId ? `#${e.assetId}` : '—')
    case 'location': return e.effectiveLocationId ? (locations.byId.get(e.effectiveLocationId)?.name ?? '—') : '—'
    case 'type': return types.byId.get(e.entityTypeId)?.name ?? '—'
    case 'tags': return h('div', { class: 'flex flex-wrap gap-1' }, e.tagIds.map(id => tags.byId.get(id)).filter(x => x !== undefined).slice(0, 3)
      .map(tag => h(TagChip, { key: tag.id, name: tag.name, color: tag.color, icon: tag.icon })))
    case 'quantity': return h('span', { class: 'tabular-nums' }, String(e.quantity))
    case 'purchasePrice': return h('span', { class: 'tabular-nums' }, e.purchasePrice ? money(e.purchasePrice) : '—')
    case 'insured': return e.insured ? t('common.yes') : t('common.no')
    case 'archived': return e.archived ? t('common.yes') : t('common.no')
    case 'createdAt': return date(e.createdAt, 'short')
    case 'updatedAt': return date(e.updatedAt, 'short')
  }
}

const expanded = ref<ExpandedState>({})

const columns = computed<ColumnDef<EntitySummaryResponse>[]>(() => [
  ...(props.selectable
    ? [{
        id: '_select',
        header: () => h(Checkbox, {
          'modelValue': props.items.length > 0 && props.items.every(i => selected.value.includes(i.id)),
          'indeterminate': selected.value.length > 0 && !props.items.every(i => selected.value.includes(i.id)),
          'label': t('table.selectAll'),
          'onUpdate:modelValue': (v: boolean) => { selected.value = v ? props.items.map(i => i.id) : [] },
        }),
        cell: ({ row }) => h(Checkbox, {
          'modelValue': selected.value.includes(row.original.id),
          'label': t('table.selectRow', { name: row.original.name }),
          'onUpdate:modelValue': (v: boolean) => {
            selected.value = v ? [...selected.value, row.original.id] : selected.value.filter(x => x !== row.original.id)
          },
        }),
      } satisfies ColumnDef<EntitySummaryResponse>]
    : []),
  {
    id: '_expand',
    header: () => h('span', { class: 'sr-only' }, t('table.details')),
    cell: ({ row }) => h('button', {
      'type': 'button',
      'class': 'grid size-7 place-items-center rounded-full hover:bg-foreground/10',
      'aria-expanded': row.getIsExpanded(),
      'aria-label': t('table.details'),
      'onClick': () => row.toggleExpanded(),
    }, [h(ChevronRight, { class: ['size-4 transition-transform duration-spring', row.getIsExpanded() ? 'rotate-90' : ''] })]),
  },
  ...shown.value.map<ColumnDef<EntitySummaryResponse>>(col => ({
    id: col,
    header: () => t(`table.columns.${col}`),
    cell: ({ row }) => cell(col as EntityColumn, row.original),
  })),
])

const table = useVueTable({
  get data() { return props.items as EntitySummaryResponse[] },
  get columns() { return columns.value },
  state: { get expanded() { return expanded.value } },
  onExpandedChange: (u) => { expanded.value = typeof u === 'function' ? u(expanded.value) : u },
  getRowId: r => r.id,
  getCoreRowModel: getCoreRowModel(),
  getExpandedRowModel: getExpandedRowModel(),
  getRowCanExpand: () => true,
})

// Reordenar columnas arrastrando la cabecera (persistido en preferencias).
const dragging = ref<string | null>(null)
function drop(target: string) {
  const from = dragging.value
  dragging.value = null
  if (!from || from === target || props.fixedColumns) return
  const o = order.value
  prefs.value.tableColumnOrder = move(o, o.indexOf(from), o.indexOf(target))
}
function moveBy(col: string, delta: number) {
  const o = order.value
  const i = o.indexOf(col)
  prefs.value.tableColumnOrder = move(o, i, Math.min(o.length - 1, Math.max(1, i + delta)))
}
function toggle(col: string) {
  prefs.value.tableHiddenColumns = toggleHidden(prefs.value.tableHiddenColumns, col)
}
const isData = (id: string) => !id.startsWith('_')
</script>

<template>
  <div class="liquid-glass-surface overflow-hidden">
    <div v-if="!fixedColumns" class="flex justify-end px-3 pt-3">
      <Popover align="end">
        <template #trigger>
          <button type="button" class="glass-thin liquid-glass-pill inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium">
            <Columns3 class="size-3.5" aria-hidden="true" /> {{ t('table.columnsMenu') }}
          </button>
        </template>
        <ul class="space-y-0.5">
          <li v-for="col in order" :key="col" class="flex items-center gap-2 rounded-2xl px-2 py-1.5 text-sm">
            <Checkbox
              :model-value="!prefs.tableHiddenColumns.includes(col)"
              :disabled="(PINNED_COLUMNS as readonly string[]).includes(col)"
              :label="t(`table.columns.${col}`)"
              @update:model-value="toggle(col)"
            />
            <span class="flex-1">{{ t(`table.columns.${col}`) }}</span>
            <button v-if="col !== 'name'" type="button" class="rounded-full p-1 hover:bg-foreground/10" :aria-label="t('table.moveUp', { col: t(`table.columns.${col}`) })" @click="moveBy(col, -1)">
              <ArrowUp class="size-3.5" aria-hidden="true" />
            </button>
            <button v-if="col !== 'name'" type="button" class="rounded-full p-1 hover:bg-foreground/10" :aria-label="t('table.moveDown', { col: t(`table.columns.${col}`) })" @click="moveBy(col, 1)">
              <ArrowDown class="size-3.5" aria-hidden="true" />
            </button>
          </li>
        </ul>
        <button type="button" class="mt-1 w-full rounded-2xl px-2 py-1.5 text-xs text-primary hover:bg-foreground/5" @click="prefs.tableColumnOrder = [...ENTITY_COLUMNS]; prefs.tableHiddenColumns = []">
          {{ t('table.resetColumns') }}
        </button>
      </Popover>
    </div>
    <div class="overflow-x-auto">
      <table class="w-full min-w-[40rem] text-sm">
        <thead>
          <tr v-for="hg in table.getHeaderGroups()" :key="hg.id" class="border-b border-foreground/10">
            <th
              v-for="header in hg.headers"
              :key="header.id"
              scope="col"
              class="vibrancy whitespace-nowrap px-3 py-3 text-left text-xs font-semibold uppercase tracking-wide"
              :class="[isData(header.id) ? '' : 'w-10', dragging === header.id ? 'opacity-50' : '']"
              :draggable="isData(header.id) && !fixedColumns && header.id !== 'name'"
              :aria-sort="orderBy === SORTABLE[header.id] ? (orderDirection === 'desc' ? 'descending' : 'ascending') : undefined"
              @dragstart="dragging = header.id"
              @dragover.prevent
              @drop="drop(header.id)"
            >
              <span class="inline-flex items-center gap-1">
                <GripVertical v-if="isData(header.id) && !fixedColumns && header.id !== 'name'" class="size-3 cursor-grab opacity-40" aria-hidden="true" />
                <button v-if="SORTABLE[header.id]" type="button" class="inline-flex items-center gap-1 uppercase hover:text-foreground" @click="emit('sort', SORTABLE[header.id]!)">
                  <FlexRender :render="header.column.columnDef.header" :props="header.getContext()" />
                  <ArrowDown v-if="orderBy === SORTABLE[header.id] && orderDirection === 'desc'" class="size-3" aria-hidden="true" />
                  <ArrowUp v-else-if="orderBy === SORTABLE[header.id]" class="size-3" aria-hidden="true" />
                </button>
                <FlexRender v-else :render="header.column.columnDef.header" :props="header.getContext()" />
              </span>
            </th>
          </tr>
        </thead>
        <tbody>
          <template v-for="row in table.getRowModel().rows" :key="row.id">
            <tr class="border-b border-foreground/5 transition-colors hover:bg-foreground/[0.03]" :class="selected.includes(row.id) ? 'bg-primary/5' : ''">
              <td v-for="c in row.getVisibleCells()" :key="c.id" class="px-3 py-2.5 align-middle" :class="c.column.id === 'name' ? 'max-w-xs' : 'whitespace-nowrap'">
                <FlexRender :render="c.column.columnDef.cell" :props="c.getContext()" />
              </td>
            </tr>
            <tr v-if="row.getIsExpanded()" class="border-b border-foreground/5">
              <td :colspan="row.getVisibleCells().length" class="px-6 py-3">
                <p class="whitespace-pre-line text-sm">
                  {{ row.original.description || t('entity.noDescription') }}
                </p>
              </td>
            </tr>
          </template>
          <tr v-if="items.length === 0">
            <td :colspan="columns.length" class="vibrancy px-3 py-10 text-center">
              {{ t('common.noResults') }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
