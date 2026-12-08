<script setup lang="ts">
import { ChevronsDownUp, ChevronsUpDown, Plus } from 'lucide-vue-next'
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta, useRoute, useRouter } from '#imports'
import { useUserApi } from '../../adapters/composables/use-user-api'
import { toTreeNode } from '../../adapters/gateways'
import { usePreferences } from '../../application/composables/use-view-preferences-sync'
import type { TreeNode } from '../../domain/models'
import { decodeExpanded, encodeExpanded, expandableIds, filterTree } from '../../domain/tree-state'
import PageHeader from '../components/App/PageHeader.vue'
import TreeItem from '../components/Location/TreeItem.vue'
import { Button } from '../components/ui/button'
import { Switch } from '../components/ui/switch'
import { openDialog } from '../composables/use-dialogs'
import { useLiveReload } from '../composables/use-live-reload'

/**
 * Árbol jerárquico de ubicaciones (sección 5.2): estado de expansión en la
 * URL con hashes de 8 caracteres y conmutador `showItems` (preferencia).
 */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const api = useUserApi()
const prefs = usePreferences()
const tree = shallowRef<TreeNode[]>([])
const expanded = ref<Set<string>>(new Set())
const filter = ref('')

async function load() {
  tree.value = (await api.items.tree(prefs.value.showLocationItems).catch(() => [])).map(toTreeNode)
  expanded.value = decodeExpanded(route.hash, tree.value)
}
useLiveReload(['entity.mutation', 'location.mutation'], load)
watch(() => prefs.value.showLocationItems, () => void load())

function sync() {
  const hash = encodeExpanded(expanded.value)
  void router.replace({ query: route.query, hash: hash ? `#${hash}` : '' })
}
function toggle(id: string) {
  const s = new Set(expanded.value)
  if (s.has(id)) s.delete(id)
  else s.add(id)
  expanded.value = s
  sync()
}
function expandAll() {
  expanded.value = new Set(expandableIds(tree.value))
  sync()
}
function collapseAll() {
  expanded.value = new Set()
  sync()
}
const visible = computed(() => filterTree(tree.value, filter.value))
// Al filtrar se expande todo lo que coincide.
const shownExpanded = computed(() => (filter.value.trim() ? new Set(expandableIds(visible.value)) : expanded.value))
</script>

<template>
  <div>
    <PageHeader :title="t('nav.locations')" :subtitle="t('location.treeHelp')">
      <Button @click="openDialog('create-location')">
        <Plus aria-hidden="true" /> {{ t('actions.createLocation') }}
      </Button>
    </PageHeader>
    <div class="liquid-glass-surface space-y-3 p-4">
      <div class="flex flex-wrap items-center gap-2">
        <input
          v-model="filter"
          type="search"
          :placeholder="t('location.filter')"
          :aria-label="t('location.filter')"
          class="glass-thin h-10 min-w-0 flex-1 rounded-full px-4 text-sm focus-visible:ring-2 focus-visible:ring-ring"
        >
        <label class="flex items-center gap-2 text-sm">
          <Switch v-model="prefs.showLocationItems" /> {{ t('location.showItems') }}
        </label>
        <Button variant="ghost" size="icon" :aria-label="t('location.expandAll')" @click="expandAll">
          <ChevronsUpDown aria-hidden="true" />
        </Button>
        <Button variant="ghost" size="icon" :aria-label="t('location.collapseAll')" @click="collapseAll">
          <ChevronsDownUp aria-hidden="true" />
        </Button>
      </div>
      <ul role="tree" :aria-label="t('nav.locations')">
        <TreeItem v-for="n in visible" :key="n.id" :node="n" :expanded="shownExpanded" :level="1" @toggle="toggle" />
      </ul>
      <p v-if="visible.length === 0" class="vibrancy py-8 text-center text-sm">
        {{ t('common.noResults') }}
      </p>
    </div>
  </div>
</template>
