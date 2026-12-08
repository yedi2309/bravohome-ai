<script setup lang="ts">
import EditForm from '../../../components/Entity/EditForm.vue'
import { useEntityPage } from '../../../composables/use-entity-page'

const { entity, reload } = useEntityPage()
</script>

<template>
  <EditForm v-if="entity" :entity="entity" @saved="reload" />
</template>
