<script setup lang="ts">
import { onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { definePageMeta, useRoute } from '#imports'
import type { LabelTemplateResponse } from '../../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../../adapters/composables/use-user-api'
import EmptyState from '../../../components/App/EmptyState.vue'
import PageHeader from '../../../components/App/PageHeader.vue'
import EditorCanvas from '../../../components/LabelTemplate/Editor/Canvas.vue'
import { errorMessage } from '../../../lib/notify'

definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const route = useRoute()
const api = useUserApi()
const tpl = shallowRef<LabelTemplateResponse | null>(null)
const title = ref('')
const error = ref<unknown>(null)
onMounted(async () => {
  try {
    tpl.value = await api.labelTemplates.get(String(route.params.id))
    title.value = tpl.value.name
  }
  catch (err) {
    error.value = err
  }
})
</script>

<template>
  <div>
    <EmptyState v-if="error" :title="t('entity.notFound')" :text="errorMessage(t, error)" />
    <template v-else-if="tpl">
      <PageHeader :title="title">
        <template #before>
          <NuxtLink to="/label-templates" class="vibrancy text-sm hover:underline">
            ← {{ t('nav.labelTemplates') }}
          </NuxtLink>
        </template>
      </PageHeader>
      <EditorCanvas :template="tpl" @saved="s => (title = s.name)" />
    </template>
  </div>
</template>
