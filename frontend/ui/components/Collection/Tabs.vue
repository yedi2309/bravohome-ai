<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { useRoute } from '#imports'
import { useCollections } from '../../../application/composables/use-collections'
import PageHeader from '../App/PageHeader.vue'

/** Cabecera y pestañas de /collection/*. */
defineProps<{ title: string, subtitle?: string }>()
const { t } = useI18n()
const route = useRoute()
const { active } = useCollections()
const TABS = ['members', 'invites', 'notifiers', 'entity-types', 'tools', 'settings'] as const
</script>

<template>
  <div class="mb-6 space-y-4">
    <PageHeader :title="title" :subtitle="subtitle ?? active?.name">
      <slot />
    </PageHeader>
    <nav class="glass-thin inline-flex max-w-full gap-1 overflow-x-auto rounded-full p-1" :aria-label="t('nav.collection')">
      <NuxtLink
        v-for="tab in TABS"
        :key="tab"
        :to="`/collection/${tab}`"
        class="liquid-glass-pill whitespace-nowrap px-4 py-2 text-sm font-medium"
        :class="route.path === `/collection/${tab}` ? 'glass-selected text-primary' : 'text-foreground/75'"
        :aria-current="route.path === `/collection/${tab}` ? 'page' : undefined"
      >
        {{ t(`collection.tabs.${tab}`) }}
      </NuxtLink>
    </nav>
  </div>
</template>
