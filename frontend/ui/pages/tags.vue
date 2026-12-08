<script setup lang="ts">
import { Plus } from 'lucide-vue-next'
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { definePageMeta } from '#imports'
import { useTagStore } from '../../application/stores/tag-store'
import type { Tag } from '../../domain/models'
import EmptyState from '../components/App/EmptyState.vue'
import PageHeader from '../components/App/PageHeader.vue'
import TagChip from '../components/Tag/Chip.vue'
import { Button } from '../components/ui/button'
import { openDialog } from '../composables/use-dialogs'

/** Etiquetas jerárquicas de la colección (hasta 5 niveles). */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const store = useTagStore()
onMounted(() => void store.refresh().catch(() => undefined))

interface Row { tag: Tag, depth: number }
const rows = computed<Row[]>(() => {
  const children = new Map<string | null, Tag[]>()
  for (const tag of store.allTags) {
    const k = tag.parentId && store.byId.has(tag.parentId) ? tag.parentId : null
    children.set(k, [...(children.get(k) ?? []), tag])
  }
  const out: Row[] = []
  const walk = (parent: string | null, depth: number) => {
    for (const tag of (children.get(parent) ?? []).sort((a, b) => a.name.localeCompare(b.name))) {
      out.push({ tag, depth })
      if (depth < 6) walk(tag.id, depth + 1)
    }
  }
  walk(null, 0)
  return out
})
</script>

<template>
  <div>
    <PageHeader :title="t('nav.tags')" :subtitle="t('tag.subtitle', { count: store.allTags.length })">
      <Button @click="openDialog('create-tag')">
        <Plus aria-hidden="true" /> {{ t('actions.createTag') }}
      </Button>
    </PageHeader>
    <EmptyState v-if="store.loaded && rows.length === 0" :title="t('tag.none')" />
    <ul v-else class="liquid-glass-surface divide-y divide-foreground/5 p-2">
      <li v-for="r in rows" :key="r.tag.id">
        <NuxtLink :to="`/tag/${r.tag.id}`" class="flex items-center gap-3 rounded-2xl px-3 py-2.5 hover:bg-foreground/5" :style="{ paddingLeft: `${0.75 + r.depth * 1.5}rem` }">
          <TagChip :name="r.tag.name" :color="r.tag.color" :icon="r.tag.icon" />
          <span class="vibrancy min-w-0 flex-1 truncate text-sm">{{ r.tag.description }}</span>
          <span class="vibrancy text-xs tabular-nums">{{ t('inventory.items', { count: r.tag.entityCount }) }}</span>
        </NuxtLink>
      </li>
    </ul>
  </div>
</template>
