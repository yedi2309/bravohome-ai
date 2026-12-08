<script setup lang="ts">
import fuzzysort from 'fuzzysort'
import { Check, Plus } from 'lucide-vue-next'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useTagStore } from '../../../application/stores/tag-store'
import { openDialog } from '../../composables/use-dialogs'
import { Popover } from '../ui/popover'
import TagChip from './Chip.vue'

/**
 * Selector múltiple de etiquetas jerárquicas. Muestra la ruta de cada una y
 * permite crear una etiqueta nueva con el texto buscado.
 */
defineProps<{ id?: string, placeholder?: string, allowCreate?: boolean }>()
const model = defineModel<string[]>({ default: () => [] })
const { t } = useI18n()
const store = useTagStore()
const open = ref(false)
const q = ref('')

onMounted(() => void store.ensure().catch(() => undefined))

const options = computed(() => store.allTags.map((tag) => {
  const path = [...store.getAncestors(tag.id)].reverse().map(a => a.name)
  return { ...tag, label: [...path, tag.name].join(' › ') }
}))
const filtered = computed(() => (q.value.trim() === ''
  ? options.value
  : fuzzysort.go(q.value, options.value, { key: 'label', limit: 50 }).map(r => r.obj)))
const chosen = computed(() => model.value.map(id => store.byId.get(id)).filter(x => x !== undefined))

function toggle(id: string) {
  model.value = model.value.includes(id) ? model.value.filter(x => x !== id) : [...model.value, id]
}

async function create() {
  open.value = false
  const res = await openDialog('create-tag', { name: q.value.trim() })
  if (res) {
    await store.refresh()
    model.value = [...model.value, res.id]
  }
  q.value = ''
}
</script>

<template>
  <div class="space-y-2">
    <Popover v-model:open="open">
      <template #trigger>
        <button :id="id" type="button" role="combobox" :aria-expanded="open" class="glass-thin flex min-h-11 w-full flex-wrap items-center gap-1.5 rounded-2xl px-3 py-2 text-left text-sm">
          <template v-if="chosen.length">
            <TagChip v-for="tag in chosen" :key="tag.id" :name="tag.name" :color="tag.color" :icon="tag.icon" removable @remove="toggle(tag.id)" />
          </template>
          <span v-else class="text-muted-foreground">{{ placeholder ?? t('tag.choose') }}</span>
        </button>
      </template>
      <input
        v-model="q"
        type="search"
        :placeholder="t('common.search')"
        :aria-label="t('common.search')"
        class="glass-thin mb-2 h-10 w-full rounded-full px-4 text-sm focus-visible:ring-2 focus-visible:ring-ring"
      >
      <ul role="listbox" aria-multiselectable="true" class="max-h-72 overflow-y-auto">
        <li v-for="o in filtered" :key="o.id" role="option" :aria-selected="model.includes(o.id)">
          <button type="button" class="flex w-full items-center gap-2 rounded-2xl px-3 py-2 text-left text-sm hover:bg-foreground/5" @click="toggle(o.id)">
            <span class="size-3 shrink-0 rounded-full border border-foreground/20" :style="o.color ? { backgroundColor: o.color } : undefined" aria-hidden="true" />
            <span class="min-w-0 flex-1 truncate">{{ o.label }}</span>
            <Check v-if="model.includes(o.id)" class="size-4 text-primary" aria-hidden="true" />
          </button>
        </li>
        <li v-if="allowCreate !== false && q.trim()">
          <button type="button" class="flex w-full items-center gap-2 rounded-2xl px-3 py-2 text-left text-sm text-primary hover:bg-foreground/5" @click="create">
            <Plus class="size-4" aria-hidden="true" /> {{ t('tag.createNamed', { name: q.trim() }) }}
          </button>
        </li>
      </ul>
    </Popover>
  </div>
</template>
