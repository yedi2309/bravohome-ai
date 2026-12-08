<script setup lang="ts">
import { Save, Search, Trash2 } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { definePageMeta, navigateTo, useRoute } from '#imports'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useTagStore } from '../../../application/stores/tag-store'
import { validateTagColor } from '../../../domain/tags'
import EmptyState from '../../components/App/EmptyState.vue'
import PageHeader from '../../components/App/PageHeader.vue'
import TagForm, { type TagDraft } from '../../components/Tag/Form.vue'
import { Button } from '../../components/ui/button'
import { openDialog } from '../../composables/use-dialogs'
import { errorMessage, notifyError, notifySuccess } from '../../lib/notify'

/** Edición de etiqueta: color WCAG, icono y padre sin ciclos. */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const route = useRoute()
const api = useUserApi()
const store = useTagStore()
const id = computed(() => String(route.params.id))
const draft = ref<TagDraft | null>(null)
const count = ref(0)
const error = ref<unknown>(null)
const busy = ref(false)

watch(id, async (v) => {
  error.value = null
  try {
    const tag = await api.tags.get(v)
    draft.value = { name: tag.name, description: tag.description, color: tag.color, icon: tag.icon, parentId: tag.parentId }
    count.value = tag.entityCount
  }
  catch (err) {
    error.value = err
  }
}, { immediate: true })

const valid = computed(() => !!draft.value?.name.trim() && validateTagColor(draft.value.color).ok)

async function save() {
  if (!draft.value || !valid.value) return
  busy.value = true
  try {
    await api.tags.update(id.value, { ...draft.value, name: draft.value.name.trim() })
    void store.refresh()
    notifySuccess(t('common.saved'))
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}

async function remove() {
  const ok = await openDialog('confirm', { title: t('tag.deleteTitle', { name: draft.value?.name ?? '' }), message: t('tag.deleteMessage'), destructive: true, confirm: t('common.delete') })
  if (!ok) return
  try {
    await api.tags.delete(id.value)
    void store.refresh()
    await navigateTo('/tags')
  }
  catch (err) {
    notifyError(t, err)
  }
}
</script>

<template>
  <div class="mx-auto max-w-2xl">
    <EmptyState v-if="error" :title="t('entity.notFound')" :text="errorMessage(t, error)" />
    <template v-else-if="draft">
      <PageHeader :title="draft.name || t('tag.untitled')" :subtitle="t('inventory.items', { count })">
        <Button variant="glass" as-child>
          <NuxtLink :to="{ path: '/search', query: { tags: id } }">
            <Search aria-hidden="true" /> {{ t('tag.showItems') }}
          </NuxtLink>
        </Button>
        <Button variant="ghost" class="text-destructive" @click="remove">
          <Trash2 aria-hidden="true" /> {{ t('common.delete') }}
        </Button>
      </PageHeader>
      <form class="liquid-glass-surface space-y-5 p-5" @submit.prevent="save">
        <TagForm v-model="draft" :self-id="id" />
        <div class="flex justify-end">
          <Button type="submit" :disabled="busy || !valid">
            <Save aria-hidden="true" /> {{ t('common.save') }}
          </Button>
        </div>
      </form>
    </template>
  </div>
</template>
