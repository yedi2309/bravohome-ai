<script setup lang="ts">
import fuzzysort from 'fuzzysort'
import { Check, Plus } from 'lucide-vue-next'
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useTagStore } from '../../../application/stores/tag-store'
import { findTagByName, splitTagInput, uniqueTagNames } from '../../../domain/tags'
import { notifyError } from '../../lib/notify'
import { Popover } from '../ui/popover'
import TagChip from './Chip.vue'

/**
 * Selector múltiple de etiquetas jerárquicas. Muestra la ruta de cada una.
 * Lo escrito con comas o punto y coma (o al pulsar Enter) se añade de una
 * vez: cada nombre reutiliza la etiqueta que ya existe (sin distinguir
 * mayúsculas ni acentos) y, si `allowCreate`, crea las que faltan.
 */
const props = withDefaults(defineProps<{ id?: string, placeholder?: string, allowCreate?: boolean }>(), { id: undefined, placeholder: undefined, allowCreate: true })
const model = defineModel<string[]>({ default: () => [] })
const { t } = useI18n()
const api = useUserApi()
const store = useTagStore()
const open = ref(false)
const q = ref('')
const busy = ref(false)

onMounted(() => void store.ensure().catch(() => undefined))

const options = computed(() => store.allTags.map((tag) => {
  const path = [...store.getAncestors(tag.id)].reverse().map(a => a.name)
  return { ...tag, label: [...path, tag.name].join(' › ') }
}))
const filtered = computed(() => (q.value.trim() === ''
  ? options.value
  : fuzzysort.go(q.value, options.value, { key: 'label', limit: 50 }).map(r => r.obj)))
const chosen = computed(() => model.value.map(id => store.byId.get(id)).filter(x => x !== undefined))
/** El texto escrito no coincide con ninguna etiqueta: se ofrece crearla. */
const canCreate = computed(() => props.allowCreate && q.value.trim() !== '' && !findTagByName(store.allTags, q.value))

function toggle(id: string) {
  model.value = model.value.includes(id) ? model.value.filter(x => x !== id) : [...model.value, id]
}

// Las altas van en serie: escribir "a,b," deprisa no debe pisar el modelo
// ni crear dos veces la misma etiqueta.
let queue: Promise<void> = Promise.resolve()

/** Añade las etiquetas por nombre, creando las que no existen. */
function addNames(names: readonly string[]): Promise<void> {
  if (names.length === 0) return queue
  queue = queue.then(() => addNow(names))
  return queue
}

async function addNow(names: readonly string[]) {
  busy.value = true
  const ids = [...model.value]
  let created = false
  try {
    for (const name of names) {
      let tag: { id: string } | undefined = findTagByName(store.allTags, name)
      if (!tag && props.allowCreate) {
        tag = await api.tags.create({ name, description: '', color: '', icon: '', parentId: null })
        created = true
      }
      if (tag && !ids.includes(tag.id)) ids.push(tag.id)
    }
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    if (created) await store.refresh().catch(() => undefined)
    model.value = ids
    busy.value = false
  }
}

// Al escribir o pegar una coma o un punto y coma, se añaden los nombres completos.
watch(q, (text) => {
  const { names, rest } = splitTagInput(text)
  if (names.length === 0) return
  q.value = rest.trimStart()
  void addNames(names)
})

/** Enter (o el botón «Crear») añade lo que queda escrito. */
function commit() {
  const names = uniqueTagNames([q.value])
  q.value = ''
  void addNames(names)
}

// El formulario de alta añade por nombre las etiquetas nuevas que propone la
// IA cuando la persona las acepta (misma cola, misma deduplicación).
defineExpose({ addNames: (names: readonly string[]) => addNames(uniqueTagNames(names)) })
</script>

<template>
  <div class="space-y-2">
    <Popover v-model:open="open">
      <template #trigger>
        <button :id="id" type="button" role="combobox" :aria-expanded="open" :aria-busy="busy" class="glass-thin flex min-h-11 w-full flex-wrap items-center gap-1.5 rounded-2xl px-3 py-2 text-left text-sm">
          <template v-if="chosen.length">
            <TagChip v-for="tag in chosen" :key="tag.id" :name="tag.name" :color="tag.color" :icon="tag.icon" removable @remove="toggle(tag.id)" />
          </template>
          <span v-else class="text-muted-foreground">{{ placeholder ?? t('tag.choose') }}</span>
        </button>
      </template>
      <input
        v-model="q"
        type="search"
        :placeholder="allowCreate ? t('tag.typeMany') : t('common.search')"
        :aria-label="allowCreate ? t('tag.typeMany') : t('common.search')"
        enterkeyhint="done"
        class="glass-thin mb-2 h-10 w-full rounded-full px-4 text-sm focus-visible:ring-2 focus-visible:ring-ring"
        @keydown.enter.prevent="commit"
      >
      <ul role="listbox" aria-multiselectable="true" class="max-h-72 overflow-y-auto">
        <li v-for="o in filtered" :key="o.id" role="option" :aria-selected="model.includes(o.id)">
          <button type="button" class="flex w-full items-center gap-2 rounded-2xl px-3 py-2 text-left text-sm hover:bg-foreground/5" @click="toggle(o.id)">
            <span class="size-3 shrink-0 rounded-full border border-foreground/20" :style="o.color ? { backgroundColor: o.color } : undefined" aria-hidden="true" />
            <span class="min-w-0 flex-1 truncate">{{ o.label }}</span>
            <Check v-if="model.includes(o.id)" class="size-4 text-primary" aria-hidden="true" />
          </button>
        </li>
        <li v-if="canCreate">
          <button type="button" :disabled="busy" class="flex w-full items-center gap-2 rounded-2xl px-3 py-2 text-left text-sm text-primary hover:bg-foreground/5" @click="commit">
            <Plus class="size-4" aria-hidden="true" /> {{ t('tag.createNamed', { name: q.trim() }) }}
          </button>
        </li>
      </ul>
    </Popover>
  </div>
</template>
