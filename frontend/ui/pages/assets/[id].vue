<script setup lang="ts">
import { onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta, navigateTo, useRoute } from '#imports'
import type { EntitySummaryResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { resolveAssetMatches } from '../../../domain/scan'
import PageHeader from '../../components/App/PageHeader.vue'
import EntityResults from '../../components/Entity/Results.vue'
import { notifyError } from '../../lib/notify'

/** Resolución de Asset ID: 0 -> /home, 1 -> ficha, N -> desambiguación. */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const route = useRoute()
const api = useUserApi()
const matches = shallowRef<EntitySummaryResponse[]>([])
const done = ref(false)

onMounted(async () => {
  const id = String(route.params.id)
  try {
    const res = await api.assets.get(id)
    const r = resolveAssetMatches(res.items)
    if (r.kind === 'none') {
      notifyError(t, new Error(t('assets.notFound', { id })))
      await navigateTo('/home', { replace: true })
    }
    else if (r.kind === 'one') {
      await navigateTo(r.path, { replace: true })
    }
    else {
      matches.value = [...r.items]
    }
  }
  catch {
    await navigateTo('/home', { replace: true })
  }
  finally {
    done.value = true
  }
})
</script>

<template>
  <div>
    <PageHeader :title="t('assets.title', { id: String(route.params.id) })" :subtitle="matches.length ? t('assets.many', { count: matches.length }) : t('common.loading')" />
    <EntityResults v-if="done && matches.length" :items="matches" :paginate="false" view="card" :selectable="false" />
  </div>
</template>
