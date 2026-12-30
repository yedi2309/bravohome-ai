<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink, NuxtPage } from '#components'
import { definePageMeta, useRoute } from '#imports'
import AttachmentEditDialog from '../../components/Item/AttachmentEditDialog.vue'
import AttachmentLinkDialog from '../../components/Item/AttachmentLinkDialog.vue'
import DuplicateDialog from '../../components/Item/DuplicateDialog.vue'
import IconPicker from '../../components/Location/IconPicker.vue'
import EmptyState from '../../components/App/EmptyState.vue'
import Breadcrumbs from '../../components/Entity/Breadcrumbs.vue'
import { provideEntityPage } from '../../composables/use-entity-page'
import { useLiveReload } from '../../composables/use-live-reload'
import { errorMessage } from '../../lib/notify'

/** Ficha de artículo: pestañas Detalles, Editar y Mantenimiento (rutas hijas). */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const route = useRoute()
const id = computed(() => String(route.params.id))
const page = provideEntityPage(() => id.value)
watch(id, () => void page.reload())
useLiveReload(['entity.mutation'], page.reload)

const tabs = computed(() => [
  { to: `/item/${id.value}`, label: t('item.tabs.details') },
  { to: `/item/${id.value}/edit`, label: t('item.tabs.edit') },
  { to: `/item/${id.value}/maintenance`, label: t('item.tabs.maintenance') },
])
</script>

<template>
  <div class="space-y-5">
    <EmptyState v-if="page.error.value && !page.entity.value" :title="t('entity.notFound')" :text="errorMessage(t, page.error.value)" />
    <template v-else-if="page.entity.value">
      <Breadcrumbs :path="page.path.value" />
      <nav class="glass-thin inline-flex max-w-full gap-1 overflow-x-auto rounded-full p-1" :aria-label="t('item.tabs.label')">
        <NuxtLink
          v-for="tab in tabs"
          :key="tab.to"
          :to="tab.to"
          class="liquid-glass-pill whitespace-nowrap px-4 py-2 text-sm font-medium"
          :class="route.path === tab.to ? 'glass-selected text-primary' : 'text-foreground/75'"
          :aria-current="route.path === tab.to ? 'page' : undefined"
        >
          {{ tab.label }}
        </NuxtLink>
      </nav>
      <NuxtPage />
    </template>
    <p v-else class="vibrancy py-12 text-center">
      {{ t('common.loading') }}
    </p>
    <DuplicateDialog />
    <AttachmentEditDialog />
    <AttachmentLinkDialog />
    <IconPicker />
  </div>
</template>
