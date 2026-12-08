<script setup lang="ts">
import { FileStack, PackagePlus, Plus } from 'lucide-vue-next'
import { shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { definePageMeta, navigateTo } from '#imports'
import type { TemplateResponse } from '../../adapters/api/types/data-contracts'
import { useUserApi } from '../../adapters/composables/use-user-api'
import EmptyState from '../components/App/EmptyState.vue'
import PageHeader from '../components/App/PageHeader.vue'
import { Button } from '../components/ui/button'
import { openDialog } from '../composables/use-dialogs'
import { useLiveReload } from '../composables/use-live-reload'
import { notifyError } from '../lib/notify'

/** Plantillas de artículo: valores por defecto y campos personalizados. */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const api = useUserApi()
const list = shallowRef<TemplateResponse[]>([])
async function load() {
  list.value = await api.templates.list().catch(() => [])
}
useLiveReload(['group.mutation'], load)

async function create() {
  try {
    const tp = await api.templates.create({ name: t('template.newName') })
    await navigateTo(`/template/${tp.id}`)
  }
  catch (err) {
    notifyError(t, err)
  }
}
</script>

<template>
  <div>
    <PageHeader :title="t('nav.templates')" :subtitle="t('template.subtitle')">
      <Button @click="create">
        <Plus aria-hidden="true" /> {{ t('template.create') }}
      </Button>
    </PageHeader>
    <EmptyState v-if="list.length === 0" :icon="FileStack" :title="t('template.none')" :text="t('template.noneHelp')" />
    <ul v-else class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
      <li v-for="tp in list" :key="tp.id" class="liquid-glass-surface flex flex-col gap-3 p-5">
        <NuxtLink :to="`/template/${tp.id}`" class="space-y-1">
          <p class="font-semibold hover:underline">
            {{ tp.name }}
          </p>
          <p class="vibrancy line-clamp-2 text-sm">
            {{ tp.description || tp.defaultName || '—' }}
          </p>
        </NuxtLink>
        <p class="vibrancy text-xs">
          {{ t('template.fieldCount', { count: tp.fields.length }) }}
        </p>
        <Button variant="glass" size="sm" class="mt-auto self-start" @click="openDialog('create-item', { templateId: tp.id })">
          <PackagePlus aria-hidden="true" /> {{ t('template.useIt') }}
        </Button>
      </li>
    </ul>
  </div>
</template>
