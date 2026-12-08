<script setup lang="ts">
import { ChevronRight, Package } from 'lucide-vue-next'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import type { TreeNode } from '../../../domain/models'
import { entityPath } from '../../../domain/scan'
import LocationIcon from './Icon.vue'

/** Nodo del árbol de /locations (accesible como treeitem). */
const props = defineProps<{ node: TreeNode, expanded: ReadonlySet<string>, level: number }>()
const emit = defineEmits<{ toggle: [id: string] }>()
const { t } = useI18n()
const open = computed(() => props.expanded.has(props.node.id))
const hasChildren = computed(() => props.node.children.length > 0)
</script>

<template>
  <li role="treeitem" :aria-expanded="hasChildren ? open : undefined" :aria-level="level">
    <div class="flex items-center gap-1 rounded-2xl pr-2 hover:bg-foreground/5" :style="{ paddingLeft: `${(level - 1) * 1.25}rem` }">
      <button
        v-if="hasChildren"
        type="button"
        class="grid size-8 shrink-0 place-items-center rounded-full hover:bg-foreground/10"
        :aria-label="open ? t('location.collapse', { name: node.name }) : t('location.expand', { name: node.name })"
        @click="emit('toggle', node.id)"
      >
        <ChevronRight class="size-4 transition-transform duration-spring ease-spring" :class="open ? 'rotate-90' : ''" aria-hidden="true" />
      </button>
      <span v-else class="size-8 shrink-0" aria-hidden="true" />
      <NuxtLink :to="entityPath(node)" class="flex min-w-0 flex-1 items-center gap-2.5 py-1.5">
        <LocationIcon v-if="node.isLocation" :icon="node.icon" :name="node.name" size="sm" />
        <Package v-else class="mx-2 size-4 shrink-0 opacity-50" aria-hidden="true" />
        <span class="truncate text-sm" :class="node.isLocation ? 'font-medium' : 'vibrancy'">{{ node.name }}</span>
      </NuxtLink>
      <span v-if="hasChildren" class="vibrancy text-xs tabular-nums">{{ node.children.length }}</span>
    </div>
    <ul v-if="open && hasChildren" role="group">
      <TreeItem v-for="c in node.children" :key="c.id" :node="c" :expanded="expanded" :level="level + 1" @toggle="id => emit('toggle', id)" />
    </ul>
  </li>
</template>
