<script setup lang="ts">
import { Bookmark, BookmarkPlus, Filter, Plus, Search, X } from 'lucide-vue-next'
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta, navigateTo, useRoute, useRouter } from '#imports'
import { buildQuery } from '../../adapters/api/http-client'
import type { EntitySummaryResponse } from '../../adapters/api/types/data-contracts'
import { useUserApi } from '../../adapters/composables/use-user-api'
import { usePreferences } from '../../application/composables/use-view-preferences-sync'
import { useEntityTypeStore } from '../../application/stores/entity-type-store'
import { useLocationStore } from '../../application/stores/location-store'
import { useTagStore } from '../../application/stores/tag-store'
import { MAX_SAVED_SEARCHES, type PageSize } from '../../domain/preferences'
import {
  activeFilterCount, assetIdFromHash, defaultSearchState, ORDER_FIELDS, parseSearchQuery, toEntityQuery, toSearchQuery,
  type SearchState,
} from '../../domain/search-query'
import PageHeader from '../components/App/PageHeader.vue'
import EntityResults from '../components/Entity/Results.vue'
import TagChip from '../components/Tag/Chip.vue'
import TagMultiSelect from '../components/Tag/MultiSelect.vue'
import { Badge } from '../components/ui/badge'
import { Button } from '../components/ui/button'
import { Checkbox } from '../components/ui/checkbox'
import { Field } from '../components/ui/field'
import { Input } from '../components/ui/input'
import { Popover } from '../components/ui/popover'
import { Select } from '../components/ui/select'
import { Switch } from '../components/ui/switch'
import { openDialog } from '../composables/use-dialogs'
import { useLiveReload } from '../composables/use-live-reload'
import { notifyError } from '../lib/notify'

/**
 * Búsqueda (sección 5.2): 14 parámetros sincronizados con la URL, salto
 * `#assetId`, filtro dinámico de campos personalizados y búsquedas
 * guardadas (en las preferencias sincronizadas).
 */
definePageMeta({ middleware: 'auth' })

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const api = useUserApi()
const prefs = usePreferences()
const tags = useTagStore()
const types = useEntityTypeStore()
const locations = useLocationStore()

const state = ref<SearchState>(parseSearchQuery(route.query as never, prefs.value.itemsPerTablePage))
const results = shallowRef<EntitySummaryResponse[]>([])
const total = ref(0)
const totalPrice = ref(0)
const loading = ref(false)
const showFilters = ref(activeFilterCount(state.value) > 0)
const q = ref(state.value.q)
let ctrl: AbortController | null = null

// URL -> estado (atrás/adelante del navegador, enlaces compartidos).
watch(() => route.query, (query) => {
  state.value = parseSearchQuery(query as never, prefs.value.itemsPerTablePage)
  q.value = state.value.q
})

// Estado -> URL. La consulta se lanza al cambiar la URL.
function commit(patch: Partial<SearchState>, resetPage = true) {
  const next = { ...state.value, ...patch, ...(resetPage && !('page' in patch) ? { page: 1 } : {}) }
  void router.replace({ query: toSearchQuery(next, prefs.value.itemsPerTablePage), hash: '' })
}

async function load() {
  ctrl?.abort()
  ctrl = new AbortController()
  loading.value = true
  try {
    const res = await api.items.list(toEntityQuery(state.value), ctrl.signal)
    results.value = res.items
    total.value = res.total
    totalPrice.value = res.totalPrice
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    loading.value = false
  }
}
watch(state, () => void load(), { deep: true })
useLiveReload(['entity.mutation'], load)

onMounted(() => {
  void Promise.all([tags.ensure(), types.ensure(), locations.ensure()]).catch(() => undefined)
  void loadFieldNames()
  // Salto directo: /search#000-001 busca ese Asset ID.
  const fromHash = assetIdFromHash(route.hash)
  if (fromHash) commit({ q: fromHash })
})

let qTimer: ReturnType<typeof setTimeout> | null = null
watch(q, (v) => {
  if (qTimer) clearTimeout(qTimer)
  if (v === state.value.q) return
  qTimer = setTimeout(() => commit({ q: v }), 300)
})

const page = computed({ get: () => state.value.page, set: v => commit({ page: v }, false) })
const size = computed({
  get: () => state.value.pageSize,
  set: (v: PageSize) => {
    prefs.value.itemsPerTablePage = v
    commit({ pageSize: v })
  },
})

function sort(field: string) {
  const same = state.value.orderBy === field
  commit({ orderBy: field as SearchState['orderBy'], orderDirection: same && state.value.orderDirection === 'asc' ? 'desc' : 'asc' })
}

// --- Filtros -------------------------------------------------------------
const locationOptions = computed(() => locations.Locations.map(l => ({ value: l.id, label: l.path.join(' › ') })))
const tagModel = computed({ get: () => state.value.tags, set: v => commit({ tags: v }) })

function toggleIn(key: 'locations' | 'types', id: string) {
  const list = state.value[key]
  commit({ [key]: list.includes(id) ? list.filter(x => x !== id) : [...list, id] })
}

const fieldNames = shallowRef<string[]>([])
const fieldName = ref('')
const fieldValues = shallowRef<string[]>([])
const fieldValue = ref('')
async function loadFieldNames() {
  fieldNames.value = await api.items.fields().catch(() => [])
}
watch(fieldName, async (name) => {
  fieldValue.value = ''
  fieldValues.value = name ? (await api.items.fieldValues(name).catch(() => ({ values: [] as string[] }))).values : []
})
function addField() {
  if (!fieldName.value || !fieldValue.value) return
  const f = `${fieldName.value}=${fieldValue.value}`
  if (!state.value.fields.includes(f)) commit({ fields: [...state.value.fields, f] })
  fieldName.value = ''
}

function clearFilters() {
  const d = defaultSearchState(state.value.pageSize)
  commit({ tags: d.tags, matchAllTags: false, negateTags: false, locations: [], types: [], onlyWithPhoto: false, onlyWithoutPhoto: false, archived: false, fields: [] })
}

// --- Búsquedas guardadas -------------------------------------------------
const currentQuery = computed(() => buildQuery(toSearchQuery(state.value, prefs.value.itemsPerTablePage)).slice(1))
const saveName = ref('')
function saveSearch() {
  const name = saveName.value.trim().slice(0, 60)
  if (!name) return
  const others = prefs.value.savedSearches.filter(s => s.name !== name)
  prefs.value.savedSearches = [{ name, query: currentQuery.value }, ...others].slice(0, MAX_SAVED_SEARCHES)
  saveName.value = ''
}
function openSaved(query: string) {
  void navigateTo(`/search${query ? `?${query}` : ''}`)
}
function deleteSaved(name: string) {
  prefs.value.savedSearches = prefs.value.savedSearches.filter(s => s.name !== name)
}
</script>

<template>
  <div>
    <PageHeader :title="t('nav.search')" :subtitle="t('search.summary', { count: total })">
      <Popover align="end">
        <template #trigger>
          <Button variant="glass">
            <Bookmark aria-hidden="true" /> {{ t('search.saved') }}
          </Button>
        </template>
        <ul class="max-h-64 space-y-0.5 overflow-y-auto">
          <li v-for="s in prefs.savedSearches" :key="s.name" class="flex items-center gap-1">
            <button type="button" class="min-w-0 flex-1 truncate rounded-2xl px-3 py-2 text-left text-sm hover:bg-foreground/5" @click="openSaved(s.query)">
              {{ s.name }}
            </button>
            <button type="button" class="rounded-full p-1.5 hover:bg-foreground/10" :aria-label="t('common.removeItem', { name: s.name })" @click="deleteSaved(s.name)">
              <X class="size-3.5" aria-hidden="true" />
            </button>
          </li>
          <li v-if="!prefs.savedSearches.length" class="vibrancy px-3 py-3 text-sm">
            {{ t('search.noSaved') }}
          </li>
        </ul>
        <form class="mt-2 flex gap-2 border-t border-foreground/10 pt-2" @submit.prevent="saveSearch">
          <Input v-model="saveName" :placeholder="t('search.saveAs')" maxlength="60" class="h-9" :aria-label="t('search.saveAs')" />
          <Button type="submit" size="icon" class="size-9 shrink-0" :aria-label="t('common.save')" :disabled="!saveName.trim()">
            <BookmarkPlus aria-hidden="true" />
          </Button>
        </form>
      </Popover>
      <Button @click="openDialog('create-item')">
        <Plus aria-hidden="true" /> {{ t('actions.createItem') }}
      </Button>
    </PageHeader>

    <div class="space-y-4">
      <div class="flex flex-wrap gap-2">
        <div class="relative w-full min-w-0 sm:w-auto sm:flex-1">
          <Search class="pointer-events-none absolute left-4 top-1/2 size-4 -translate-y-1/2 opacity-60" aria-hidden="true" />
          <input
            v-model="q"
            type="search"
            :aria-label="t('common.search')"
            :placeholder="t('header.searchPlaceholder')"
            class="glass h-12 w-full rounded-full pl-11 pr-4 text-base focus-visible:ring-2 focus-visible:ring-ring"
            data-testid="search-input"
          >
        </div>
        <Button variant="glass" size="lg" :aria-expanded="showFilters" aria-controls="search-filters" @click="showFilters = !showFilters">
          <Filter aria-hidden="true" /> {{ t('search.filters') }}
          <Badge v-if="activeFilterCount(state)">
            {{ activeFilterCount(state) }}
          </Badge>
        </Button>
        <Select
          :model-value="`${state.orderBy}:${state.orderDirection}`"
          :options="ORDER_FIELDS.flatMap(f => (['asc', 'desc'] as const).map(d => ({ value: `${f}:${d}`, label: `${t(`search.order.${f}`)} ${d === 'asc' ? '↑' : '↓'}` })))"
          class="min-w-0 flex-1 sm:w-52 sm:flex-none"
          :aria-label="t('search.orderBy')"
          @update:model-value="(v?: string) => { const [f, d] = (v ?? 'name:asc').split(':'); commit({ orderBy: f as SearchState['orderBy'], orderDirection: d as 'asc' | 'desc' }) }"
        />
      </div>

      <section v-if="showFilters" id="search-filters" class="liquid-glass-surface grid gap-5 p-5 md:grid-cols-2" :aria-label="t('search.filters')">
        <Field :label="t('nav.tags')" for="f-tags">
          <TagMultiSelect id="f-tags" v-model="tagModel" :allow-create="false" />
          <div class="mt-2 flex flex-wrap gap-4 px-1 text-sm">
            <label class="flex items-center gap-2"><Switch :model-value="state.matchAllTags" @update:model-value="(v: boolean) => commit({ matchAllTags: v })" /> {{ t('search.matchAll') }}</label>
            <label class="flex items-center gap-2"><Switch :model-value="state.negateTags" @update:model-value="(v: boolean) => commit({ negateTags: v })" /> {{ t('search.negate') }}</label>
          </div>
        </Field>
        <Field :label="t('inventory.locationsTitle')" for="f-loc">
          <Select id="f-loc" model-value="" :options="locationOptions" :placeholder="t('location.choose')" @update:model-value="(v?: string) => v && toggleIn('locations', v)" />
          <div class="mt-2 flex flex-wrap gap-1">
            <TagChip v-for="id in state.locations" :key="id" :name="locations.byId.get(id)?.name ?? id" removable @remove="toggleIn('locations', id)" />
          </div>
        </Field>
        <Field :label="t('entity.types')">
          <div class="flex flex-wrap gap-2">
            <button
              v-for="ty in types.allTypes"
              :key="ty.id"
              type="button"
              class="liquid-glass-pill px-3 py-1.5 text-sm"
              :class="state.types.includes(ty.id) ? 'glass-selected text-primary' : 'glass-thin'"
              :aria-pressed="state.types.includes(ty.id)"
              @click="toggleIn('types', ty.id)"
            >
              {{ ty.name }}
            </button>
          </div>
        </Field>
        <Field :label="t('search.options')">
          <div class="grid gap-2 text-sm">
            <label class="flex items-center gap-2"><Checkbox :model-value="state.onlyWithPhoto" @update:model-value="(v: boolean) => commit({ onlyWithPhoto: v, onlyWithoutPhoto: v ? false : state.onlyWithoutPhoto })" /> {{ t('search.withPhoto') }}</label>
            <label class="flex items-center gap-2"><Checkbox :model-value="state.onlyWithoutPhoto" @update:model-value="(v: boolean) => commit({ onlyWithoutPhoto: v, onlyWithPhoto: v ? false : state.onlyWithPhoto })" /> {{ t('search.withoutPhoto') }}</label>
            <label class="flex items-center gap-2"><Checkbox :model-value="state.archived" @update:model-value="(v: boolean) => commit({ archived: v })" /> {{ t('search.archived') }}</label>
          </div>
        </Field>
        <Field :label="t('search.customFields')" class="md:col-span-2">
          <div class="flex flex-wrap gap-2">
            <Select v-model="fieldName" :options="fieldNames.map(f => ({ value: f, label: f }))" :placeholder="t('search.field')" class="w-48" :aria-label="t('search.field')" />
            <Input v-model="fieldValue" :placeholder="t('search.value')" class="w-48" list="field-values" :aria-label="t('search.value')" />
            <datalist id="field-values">
              <option v-for="v in fieldValues" :key="v" :value="v" />
            </datalist>
            <Button variant="glass" :disabled="!fieldName || !fieldValue" @click="addField">
              {{ t('common.add') }}
            </Button>
          </div>
          <div class="mt-2 flex flex-wrap gap-1">
            <TagChip v-for="f in state.fields" :key="f" :name="f" removable @remove="commit({ fields: state.fields.filter(x => x !== f) })" />
          </div>
        </Field>
        <div class="md:col-span-2">
          <Button variant="ghost" size="sm" @click="clearFilters">
            {{ t('search.clear') }}
          </Button>
        </div>
      </section>

      <EntityResults
        v-model:page="page"
        v-model:size="size"
        :items="results"
        :total="total"
        :order-by="state.orderBy"
        :order-direction="state.orderDirection"
        :class="loading ? 'opacity-60 transition-opacity' : ''"
        @sort="sort"
        @changed="load"
      />
    </div>
  </div>
</template>
