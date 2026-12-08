<script setup lang="ts">
import fuzzysort from 'fuzzysort'
import { Check, ChevronsUpDown, X } from 'lucide-vue-next'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useLocationStore } from '../../../application/stores/location-store'
import { Popover } from '../ui/popover'
import LocationIcon from './Icon.vue'

/**
 * Selector de ubicación con búsqueda difusa y ruta completa. `exclude`
 * impide elegir una ubicación y sus descendientes (evita ciclos al mover).
 */
const props = defineProps<{ id?: string, placeholder?: string, exclude?: string | null, clearable?: boolean }>()
const model = defineModel<string | null>({ default: null })
const { t } = useI18n()
const store = useLocationStore()
const open = ref(false)
const q = ref('')

onMounted(() => void store.ensure().catch(() => undefined))

const options = computed(() => {
  const ex = props.exclude
  const list = store.Locations.filter(l => !ex || (l.id !== ex && !isDescendant(l.id, ex)))
  return list.map(l => ({ ...l, label: l.path.join(' › ') }))
})

/** Descendiente de `ancestor` según el árbol (no por nombre). */
function isDescendant(id: string, ancestor: string): boolean {
  const find = (nodes: typeof store.tree, inside: boolean): boolean => nodes.some(n =>
    (inside && n.id === id) || find(n.children, inside || n.id === ancestor))
  return find(store.tree, false)
}

const filtered = computed(() => (q.value.trim() === ''
  ? options.value
  : fuzzysort.go(q.value, options.value, { key: 'label', limit: 50 }).map(r => r.obj)))
const current = computed(() => (model.value ? store.byId.get(model.value) : undefined))

function pick(id: string | null) {
  model.value = id
  open.value = false
  q.value = ''
}
</script>

<template>
  <Popover v-model:open="open">
    <template #trigger>
      <button
        :id="id"
        type="button"
        role="combobox"
        :aria-expanded="open"
        class="glass-thin flex h-11 w-full items-center gap-2 rounded-2xl px-3 text-left text-sm"
      >
        <LocationIcon v-if="current" :icon="current.icon" :name="current.name" size="sm" />
        <span class="min-w-0 flex-1 truncate" :class="current ? '' : 'text-muted-foreground'">
          {{ current ? current.path.join(' › ') : (placeholder ?? t('location.choose')) }}
        </span>
        <X
          v-if="clearable && current"
          class="size-4 opacity-60 hover:opacity-100"
          role="button"
          :aria-label="t('common.clear')"
          @click.stop="pick(null)"
        />
        <ChevronsUpDown v-else class="size-4 opacity-60" aria-hidden="true" />
      </button>
    </template>
    <input
      v-model="q"
      type="search"
      :placeholder="t('common.search')"
      :aria-label="t('common.search')"
      class="glass-thin mb-2 h-10 w-full rounded-full px-4 text-sm focus-visible:ring-2 focus-visible:ring-ring"
    >
    <ul role="listbox" class="max-h-72 overflow-y-auto">
      <li v-for="o in filtered" :key="o.id" role="option" :aria-selected="o.id === model">
        <button type="button" class="flex w-full items-center gap-2 rounded-2xl px-2 py-2 text-left text-sm hover:bg-foreground/5" :style="{ paddingLeft: `${0.5 + o.depth * 0.75}rem` }" @click="pick(o.id)">
          <LocationIcon :icon="o.icon" :name="o.name" size="sm" />
          <span class="min-w-0 flex-1 truncate">{{ q ? o.label : o.name }}</span>
          <Check v-if="o.id === model" class="size-4 text-primary" aria-hidden="true" />
        </button>
      </li>
      <li v-if="filtered.length === 0" class="vibrancy px-3 py-4 text-center text-sm">
        {{ t('common.noResults') }}
      </li>
    </ul>
  </Popover>
</template>
