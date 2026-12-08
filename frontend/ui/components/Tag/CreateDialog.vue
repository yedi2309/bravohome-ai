<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useTagStore } from '../../../application/stores/tag-store'
import { validateTagColor } from '../../../domain/tags'
import { useDialog } from '../../composables/use-dialogs'
import { notifyError } from '../../lib/notify'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import TagForm, { type TagDraft } from './Form.vue'

const { t } = useI18n()
const api = useUserApi()
const store = useTagStore()
const { open, params, close } = useDialog('create-tag')
const draft = ref<TagDraft>({ name: '', description: '', color: '', icon: '', parentId: null })
const busy = ref(false)

watch(open, (v) => {
  if (v) draft.value = { name: params.value?.name ?? '', description: '', color: '', icon: '', parentId: params.value?.parentId ?? null }
})
const valid = computed(() => draft.value.name.trim() !== '' && validateTagColor(draft.value.color).ok)

async function submit() {
  if (!valid.value) return
  busy.value = true
  try {
    const tag = await api.tags.create({ ...draft.value, name: draft.value.name.trim() })
    void store.refresh()
    close({ id: tag.id })
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="open" :title="t('actions.createTag')" size="md">
    <form id="create-tag-form" @submit.prevent="submit">
      <TagForm v-model="draft" :self-id="null" />
    </form>
    <template #footer>
      <Button variant="secondary" @click="close()">
        {{ t('common.cancel') }}
      </Button>
      <Button type="submit" form="create-tag-form" :disabled="busy || !valid">
        {{ t('common.create') }}
      </Button>
    </template>
  </Dialog>
</template>
