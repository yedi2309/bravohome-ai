<script setup lang="ts">
import { Boxes, MapPin, PiggyBank, Plus, ShieldCheck } from 'lucide-vue-next'
import { computed, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { definePageMeta } from '#imports'
import type { EntitySummaryResponse, GroupStatisticsResponse, OrganizerTotalResponse } from '../../adapters/api/types/data-contracts'
import { useSession } from '../../adapters/composables/use-session'
import { useUserApi } from '../../adapters/composables/use-user-api'
import { useEntityTypeStore } from '../../application/stores/entity-type-store'
import { useLocationStore } from '../../application/stores/location-store'
import { useTagStore } from '../../application/stores/tag-store'
import PageHeader from '../components/App/PageHeader.vue'
import StatCard from '../components/App/StatCard.vue'
import EntityResults from '../components/Entity/Results.vue'
import LocationIcon from '../components/Location/Icon.vue'
import TagChip from '../components/Tag/Chip.vue'
import { Button } from '../components/ui/button'
import { openDialog } from '../composables/use-dialogs'
import { useLiveReload } from '../composables/use-live-reload'
import { useFormat } from '../lib/format'

/**
 * Dashboard (sección 5.2): 4 KPI, últimos 5 artículos con columnas fijas,
 * rejilla de ubicaciones raíz y nube de etiquetas. Se refresca con los
 * eventos WebSocket.
 */
definePageMeta({ middleware: 'auth' })

const { t } = useI18n()
const api = useUserApi()
const { user } = useSession()
const { money, number } = useFormat()
const locations = useLocationStore()
const tags = useTagStore()
const types = useEntityTypeStore()
const stats = shallowRef<GroupStatisticsResponse | null>(null)
const recent = shallowRef<EntitySummaryResponse[]>([])
const tagTotals = shallowRef<OrganizerTotalResponse[]>([])
/** Número de artículos por ubicación (no su valor). */
const locCounts = shallowRef<Map<string, number>>(new Map())

async function load() {
  const [s, r, tt, lt] = await Promise.allSettled([
    api.stats.group(),
    api.items.list({ pageSize: 5, orderBy: 'createdAt', orderDirection: 'desc', isLocation: false }),
    api.stats.tags(),
    api.stats.locations(),
    locations.ensure(),
    tags.ensure(),
    types.ensure(),
  ])
  if (s.status === 'fulfilled') stats.value = s.value
  if (r.status === 'fulfilled') recent.value = r.value.items
  if (tt.status === 'fulfilled') tagTotals.value = tt.value
  if (lt.status === 'fulfilled') locCounts.value = new Map(lt.value.map(x => [x.id, x.count]))
}

useLiveReload(['entity.mutation', 'tag.mutation', 'location.mutation'], load)

/** /search filtrado a los tipos de artículo: sin ellos, la búsqueda mezcla ubicaciones. */
const itemsLink = computed(() => {
  const query = new URLSearchParams(types.itemTypes.map(ty => ['types', ty.id]))
  return query.size ? `/search?${query}` : '/search'
})

const cloud = computed(() => {
  const max = Math.max(1, ...tagTotals.value.map(x => x.total))
  return tagTotals.value.filter(x => tags.byId.has(x.id)).map(x => ({ tag: tags.byId.get(x.id)!, weight: 0.8 + (x.total / max) * 0.7, total: x.total }))
})
const greeting = computed(() => {
  const h = new Date().getHours()
  return t(h < 12 ? 'home.morning' : h < 20 ? 'home.afternoon' : 'home.evening', { name: user.value?.name?.split(' ')[0] ?? '' })
})
</script>

<template>
  <div class="space-y-8">
    <PageHeader :title="greeting" :subtitle="t('home.subtitle')">
      <Button @click="openDialog('create-item')">
        <Plus aria-hidden="true" /> {{ t('actions.createItem') }}
      </Button>
    </PageHeader>

    <section :aria-label="t('home.kpis')" class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <StatCard :label="t('inventory.itemsTitle')" :value="stats ? number(stats.totalItems) : '—'" :icon="Boxes" :to="itemsLink" />
      <StatCard :label="t('inventory.locationsTitle')" :value="stats ? number(stats.totalLocations) : '—'" :icon="MapPin" to="/locations" />
      <StatCard :label="t('inventory.value')" :value="stats ? money(stats.totalItemPrice) : '—'" :icon="PiggyBank" />
      <StatCard :label="t('inventory.warranty')" :value="stats ? number(stats.totalWithWarranty) : '—'" :icon="ShieldCheck" />
    </section>

    <section class="space-y-3">
      <div class="flex items-center justify-between">
        <h2 class="text-xl font-semibold">
          {{ t('home.recent') }}
        </h2>
        <NuxtLink to="/search?orderBy=createdAt&orderDirection=desc" class="text-sm text-primary hover:underline">
          {{ t('common.seeAll') }}
        </NuxtLink>
      </div>
      <EntityResults :items="recent" view="table" :fixed-columns="['name', 'location', 'tags', 'purchasePrice', 'createdAt']" :selectable="false" :paginate="false" />
    </section>

    <section class="space-y-3">
      <div class="flex items-center justify-between">
        <h2 class="text-xl font-semibold">
          {{ t('inventory.locationsTitle') }}
        </h2>
        <NuxtLink to="/locations" class="text-sm text-primary hover:underline">
          {{ t('common.seeAll') }}
        </NuxtLink>
      </div>
      <ul class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
        <li v-for="l in locations.parents" :key="l.id">
          <NuxtLink :to="`/location/${l.id}`" class="liquid-glass-surface glass-press flex items-center gap-3 p-4">
            <LocationIcon :icon="l.icon" :name="l.name" size="md" />
            <span class="min-w-0">
              <span class="block truncate font-medium">{{ l.name }}</span>
              <span class="vibrancy text-xs">{{ t('inventory.items', { count: locCounts.get(l.id) ?? 0 }) }}</span>
            </span>
          </NuxtLink>
        </li>
      </ul>
    </section>

    <section v-if="cloud.length" class="space-y-3">
      <h2 class="text-xl font-semibold">
        {{ t('nav.tags') }}
      </h2>
      <div class="liquid-glass-surface flex flex-wrap items-center gap-2 p-5">
        <NuxtLink v-for="c in cloud" :key="c.tag.id" :to="{ path: '/search', query: { tags: c.tag.id } }" :style="{ fontSize: `${c.weight}rem` }" class="glass-press rounded-full">
          <TagChip :name="`${c.tag.name} · ${money(c.total)}`" :color="c.tag.color" :icon="c.tag.icon" />
        </NuxtLink>
      </div>
    </section>
  </div>
</template>
