<script setup lang="ts">
import {
  Archive, ArchiveRestore, Bluetooth, Copy, FileStack, Minus, MoreHorizontal, Plus, Printer, QrCode, Trash2,
} from 'lucide-vue-next'
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import type { EntitySummaryResponse } from '../../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../../adapters/composables/use-user-api'
import { useEntityTypeStore } from '../../../../application/stores/entity-type-store'
import { useTagStore } from '../../../../application/stores/tag-store'
import Attachments from '../../../components/Entity/Attachments.vue'
import Gallery from '../../../components/Entity/Gallery.vue'
import EntityResults from '../../../components/Entity/Results.vue'
import TagChip from '../../../components/Tag/Chip.vue'
import { Badge } from '../../../components/ui/badge'
import { Button } from '../../../components/ui/button'
import { DropdownMenu } from '../../../components/ui/menu'
import { openDialog } from '../../../composables/use-dialogs'
import { useEntityActions } from '../../../composables/use-entity-actions'
import { useEntityPage } from '../../../composables/use-entity-page'
import { useFormat } from '../../../lib/format'
import { notifyError } from '../../../lib/notify'

/** Detalles del artículo: stepper de cantidad, etiquetas, QR, sub-artículos y adjuntos. */
const { t } = useI18n()
const api = useUserApi()
const { entity, reload } = useEntityPage()
const actions = useEntityActions()
const tags = useTagStore()
const types = useEntityTypeStore()
const { money, date } = useFormat()
void tags.ensure().catch(() => undefined)
void types.ensure().catch(() => undefined)

const e = computed(() => entity.value!)
const children = shallowRef<EntitySummaryResponse[]>([])
watch(() => e.value.id, async (id) => {
  children.value = (await api.items.list({ parentIds: [id], pageSize: 96, isLocation: false }).catch(() => ({ items: [] }))).items.filter(c => c.id !== id)
}, { immediate: true })

// Stepper +/-: PATCH con la cantidad, con debounce para pulsaciones rápidas.
const qty = ref(e.value.quantity)
watch(() => e.value.quantity, (v) => { qty.value = v })
let qtyTimer: ReturnType<typeof setTimeout> | null = null
function step(delta: number) {
  qty.value = Math.max(0, qty.value + delta)
  if (qtyTimer) clearTimeout(qtyTimer)
  qtyTimer = setTimeout(async () => {
    try {
      await api.items.patch(e.value.id, { quantity: qty.value })
    }
    catch (err) {
      qty.value = e.value.quantity
      notifyError(t, err)
    }
  }, 400)
}

const details = computed(() => {
  const x = e.value
  return [
    [t('entity.type'), types.byId.get(x.entityTypeId)?.name ?? '—'],
    [t('entity.manufacturer'), x.manufacturer],
    [t('entity.modelNumber'), x.modelNumber],
    [t('entity.serialNumber'), x.serialNumber],
    [t('entity.purchaseFrom'), x.purchaseFrom],
    [t('entity.purchasePrice'), x.purchasePrice ? money(x.purchasePrice) : ''],
    [t('entity.purchaseDate'), date(x.purchaseDate) === '—' ? '' : date(x.purchaseDate)],
    [t('entity.warrantyExpires'), x.lifetimeWarranty ? t('entity.lifetime') : (date(x.warrantyExpires) === '—' ? '' : date(x.warrantyExpires))],
    [t('entity.warrantyDetails'), x.warrantyDetails],
    [t('entity.soldTo'), x.soldTo],
    [t('entity.soldPrice'), x.soldPrice ? money(x.soldPrice) : ''],
  ].filter(([, v]) => v) as [string, string][]
})

const menu = computed(() => [
  { label: t('entity.saveAsTemplate'), icon: FileStack, onSelect: () => actions.saveAsTemplate(e.value) },
  { label: e.value.archived ? t('entity.unarchive') : t('entity.archive'), icon: e.value.archived ? ArchiveRestore : Archive, onSelect: () => actions.toggleArchive(e.value) },
  null,
  { label: t('common.delete'), icon: Trash2, destructive: true, onSelect: () => actions.remove(e.value) },
])
</script>

<template>
  <div class="grid gap-5 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]">
    <div class="space-y-4">
      <Gallery :entity="e" searchable @changed="reload" />
    </div>
    <div class="space-y-4">
      <section class="liquid-glass-surface space-y-4 p-5">
        <div class="flex items-start justify-between gap-3">
          <div class="min-w-0 space-y-1">
            <div class="flex flex-wrap items-center gap-2">
              <Badge v-if="e.assetId" variant="glass" class="font-mono">
                #{{ e.assetId }}
              </Badge>
              <Badge v-if="e.archived" variant="secondary">
                {{ t('entity.archived') }}
              </Badge>
              <Badge v-if="e.insured" variant="glass">
                {{ t('entity.insured') }}
              </Badge>
            </div>
            <h1 class="text-2xl font-bold md:text-3xl" data-testid="entity-name">
              {{ e.name }}
            </h1>
          </div>
          <DropdownMenu :items="menu">
            <Button variant="glass" size="icon" :aria-label="t('common.more')">
              <MoreHorizontal aria-hidden="true" />
            </Button>
          </DropdownMenu>
        </div>

        <div class="flex flex-wrap items-center gap-3">
          <div class="glass-thin inline-flex items-center gap-1 rounded-full p-1" role="group" :aria-label="t('entity.quantity')">
            <button type="button" class="liquid-glass-pill grid size-9 place-items-center hover:bg-foreground/10" :aria-label="t('entity.decrease')" :disabled="qty <= 0" @click="step(-1)">
              <Minus class="size-4" aria-hidden="true" />
            </button>
            <output class="min-w-10 text-center text-lg font-semibold tabular-nums" aria-live="polite">{{ qty }}</output>
            <button type="button" class="liquid-glass-pill grid size-9 place-items-center hover:bg-foreground/10" :aria-label="t('entity.increase')" @click="step(1)">
              <Plus class="size-4" aria-hidden="true" />
            </button>
          </div>
          <Button variant="glass" size="sm" :title="t('entity.duplicateHint')" @click="(ev: MouseEvent) => actions.duplicate(e, ev)">
            <Copy aria-hidden="true" /> {{ t('entity.duplicate') }}
          </Button>
          <Button variant="glass" size="sm" @click="actions.print(e)">
            <Printer aria-hidden="true" /> {{ t('labels.print') }}
          </Button>
          <Button variant="glass" size="sm" @click="actions.printBle(e)">
            <Bluetooth aria-hidden="true" /> {{ t('printer.ble') }}
          </Button>
          <Button variant="glass" size="sm" @click="actions.showQr(e)">
            <QrCode aria-hidden="true" /> QR
          </Button>
        </div>

        <div v-if="e.tagIds.length" class="flex flex-wrap gap-1.5">
          <NuxtLink v-for="id in e.tagIds" :key="id" :to="`/tag/${id}`">
            <TagChip :name="tags.byId.get(id)?.name ?? '…'" :color="tags.byId.get(id)?.color" :icon="tags.byId.get(id)?.icon" />
          </NuxtLink>
        </div>
        <p v-if="e.description" class="whitespace-pre-line text-sm">
          {{ e.description }}
        </p>
      </section>

      <section v-if="details.length || e.fields.length" class="liquid-glass-surface p-5">
        <dl class="grid gap-x-6 gap-y-3 sm:grid-cols-2">
          <div v-for="[k, v] in details" :key="k">
            <dt class="vibrancy text-xs font-medium uppercase tracking-wide">
              {{ k }}
            </dt>
            <dd class="break-words text-sm">
              {{ v }}
            </dd>
          </div>
          <div v-for="f in e.fields" :key="f.id">
            <dt class="vibrancy text-xs font-medium uppercase tracking-wide">
              {{ f.name }}
            </dt>
            <dd class="break-words text-sm">
              {{ f.type === 'boolean' ? (f.booleanValue ? t('common.yes') : t('common.no')) : f.type === 'number' ? f.numberValue : f.type === 'time' ? date(f.timeValue) : f.textValue }}
            </dd>
          </div>
        </dl>
      </section>

      <section v-if="e.notes" class="liquid-glass-surface p-5">
        <h2 class="mb-2 text-lg font-semibold">
          {{ t('entity.notes') }}
        </h2>
        <p class="whitespace-pre-line text-sm">
          {{ e.notes }}
        </p>
      </section>
    </div>

    <div class="space-y-4 lg:col-span-2">
      <section class="space-y-3">
        <div class="flex items-center justify-between">
          <h2 class="text-lg font-semibold">
            {{ t('item.subItems') }}
          </h2>
          <Button variant="glass" size="sm" @click="openDialog('create-item', { parentId: e.id })">
            <Plus aria-hidden="true" /> {{ t('actions.createItem') }}
          </Button>
        </div>
        <EntityResults v-if="children.length" :items="children" :paginate="false" />
        <p v-else class="vibrancy text-sm">
          {{ t('item.noSubItems') }}
        </p>
      </section>
      <Attachments :entity="e" @changed="reload" />
    </div>
  </div>
</template>
