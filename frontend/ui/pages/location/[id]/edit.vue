<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta, useRoute } from '#imports'
import Breadcrumbs from '../../../components/Entity/Breadcrumbs.vue'
import EditForm from '../../../components/Entity/EditForm.vue'
import PageHeader from '../../../components/App/PageHeader.vue'
import IconPicker from '../../../components/Location/IconPicker.vue'
import { provideEntityPage } from '../../../composables/use-entity-page'

/** Edición de ubicación: incluye el selector de icono y la conversión Ubicación <-> Artículo. */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const route = useRoute()
const id = computed(() => String(route.params.id))
const page = provideEntityPage(() => id.value)
onMounted(() => void page.reload())
</script>

<template>
  <div class="space-y-4">
    <template v-if="page.entity.value">
      <Breadcrumbs :path="page.path.value" />
      <PageHeader :title="t('location.editTitle', { name: page.entity.value.name })" />
      <EditForm :entity="page.entity.value" @saved="page.reload" />
    </template>
    <IconPicker />
  </div>
</template>
