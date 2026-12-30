<script setup lang="ts">
import { Copy, MoreHorizontal, Pencil, Plus, Printer, QrCode, Trash2 } from 'lucide-vue-next'
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { definePageMeta, useRoute } from '#imports'
import type { EntitySummaryResponse } from '../../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../../adapters/composables/use-user-api'
import { usePreferences } from '../../../../application/composables/use-view-preferences-sync'
import type { PageSize } from '../../../../domain/preferences'
import EmptyState from '../../../components/App/EmptyState.vue'
import Attachments from '../../../components/Entity/Attachments.vue'
import Breadcrumbs from '../../../components/Entity/Breadcrumbs.vue'
import Gallery from '../../../components/Entity/Gallery.vue'
import EntityResults from '../../../components/Entity/Results.vue'
import AttachmentEditDialog from '../../../components/Item/AttachmentEditDialog.vue'
import AttachmentLinkDialog from '../../../components/Item/AttachmentLinkDialog.vue'
import DuplicateDialog from '../../../components/Item/DuplicateDialog.vue'
import LocationIcon from '../../../components/Location/Icon.vue'
import { Button } from '../../../components/ui/button'
import { DropdownMenu } from '../../../components/ui/menu'
import { openDialog } from '../../../composables/use-dialogs'
import { useEntityActions } from '../../../composables/use-entity-actions'
import { provideEntityPage } from '../../../composables/use-entity-page'
import { useLiveReload } from '../../../composables/use-live-reload'
import { errorMessage } from '../../../lib/notify'

/** Ficha de ubicación: galería, icono, breadcrumbs, artículos contenidos y sub-ubicaciones. */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const route = useRoute()
const api = useUserApi()
const prefs = usePreferences()
const actions = useEntityActions()
const id = computed(() => String(route.params.id))
const page = provideEntityPage(() => id.value)
const items = shallowRef<EntitySummaryResponse[]>([])
const subs = shallowRef<EntitySummaryResponse[]>([])
const total = ref(0)
const p = ref(1)
const size = ref<PageSize>(prefs.value.itemsPerTablePage)

async function loadChildren() {
  const [it, sl] = await Promise.all([
    api.items.list({ parentIds: [id.value], isLocation: false, page: p.value, pageSize: size.value }).catch(() => null),
    api.items.list({ parentIds: [id.value], isLocation: true, pageSize: 96 }).catch(() => null),
  ])
  items.value = it?.items ?? []
  total.value = it?.total ?? 0
  subs.value = (sl?.items ?? []).filter(x => x.id !== id.value)
}
async function load() {
  await Promise.all([page.reload(), loadChildren()])
}
useLiveReload(['entity.mutation', 'location.mutation'], load)
watch(id, () => {
  p.value = 1
  void load()
})
watch([p, size], () => void loadChildren())

const e = computed(() => page.entity.value)
const menu = computed(() => (e.value
  ? [
      { label: t('labels.print'), icon: Printer, onSelect: () => actions.print(e.value!) },
      { label: 'QR', icon: QrCode, onSelect: () => actions.showQr(e.value!) },
      { label: t('entity.duplicate'), icon: Copy, onSelect: () => actions.duplicate(e.value!) },
      null,
      { label: t('common.delete'), icon: Trash2, destructive: true, onSelect: () => actions.remove(e.value!) },
    ]
  : []))
</script>

<template>
  <div class="space-y-6">
    <EmptyState v-if="page.error.value && !e" :title="t('entity.notFound')" :text="errorMessage(t, page.error.value)" />
    <template v-else-if="e">
      <Breadcrumbs :path="page.path.value" />
      <div class="flex flex-wrap items-center gap-4">
        <LocationIcon :icon="e.icon" :name="e.name" size="xl" />
        <div class="min-w-0 flex-1">
          <h1 class="truncate text-3xl font-bold md:text-4xl" data-testid="entity-name">
            {{ e.name }}
          </h1>
          <p class="vibrancy text-sm">
            <span v-if="e.assetId" class="font-mono">#{{ e.assetId }} · </span>{{ t('inventory.items', { count: total }) }} · {{ t('inventory.locations', { count: subs.length }) }}
          </p>
        </div>
        <div class="flex gap-2">
          <Button variant="glass" as-child>
            <NuxtLink :to="`/location/${e.id}/edit`">
              <Pencil aria-hidden="true" /> {{ t('common.edit') }}
            </NuxtLink>
          </Button>
          <DropdownMenu :items="menu">
            <Button variant="glass" size="icon" :aria-label="t('common.more')">
              <MoreHorizontal aria-hidden="true" />
            </Button>
          </DropdownMenu>
        </div>
      </div>
      <p v-if="e.description" class="whitespace-pre-line text-sm">
        {{ e.description }}
      </p>
      <div v-if="e.attachments.some(a => a.type === 'photo')" class="max-w-xl">
        <Gallery :entity="e" />
      </div>

      <section v-if="subs.length" class="space-y-3">
        <h2 class="text-xl font-semibold">
          {{ t('location.subLocations') }}
        </h2>
        <ul class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
          <li v-for="s in subs" :key="s.id">
            <NuxtLink :to="`/location/${s.id}`" class="liquid-glass-surface glass-press flex items-center gap-3 p-4">
              <LocationIcon :icon="s.icon" :name="s.name" />
              <span class="truncate font-medium">{{ s.name }}</span>
            </NuxtLink>
          </li>
        </ul>
      </section>

      <section class="space-y-3">
        <div class="flex items-center justify-between">
          <h2 class="text-xl font-semibold">
            {{ t('inventory.itemsTitle') }}
          </h2>
          <div class="flex gap-2">
            <Button variant="glass" size="sm" @click="openDialog('create-location', { parentId: e.id })">
              <Plus aria-hidden="true" /> {{ t('actions.createLocation') }}
            </Button>
            <Button size="sm" @click="openDialog('create-item', { parentId: e.id })">
              <Plus aria-hidden="true" /> {{ t('actions.createItem') }}
            </Button>
          </div>
        </div>
        <EntityResults v-model:page="p" v-model:size="size" :items="items" :total="total" @changed="loadChildren" />
      </section>

      <Attachments :entity="e" @changed="page.reload" />
    </template>
    <p v-else class="vibrancy py-12 text-center">
      {{ t('common.loading') }}
    </p>
    <DuplicateDialog />
    <AttachmentEditDialog />
    <AttachmentLinkDialog />
  </div>
</template>
