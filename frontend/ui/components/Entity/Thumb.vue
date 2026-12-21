<script setup lang="ts">
import { Package } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import LocationIcon from '../Location/Icon.vue'

/** Miniatura de una entidad (thumbnail del backend, foto o icono). */
const props = defineProps<{ entity: { id: string, name: string, icon: string, isLocation: boolean, thumbnailId: string | null, imageId: string | null }, size?: 'sm' | 'md' | 'lg' }>()
const api = useUserApi()
const failed = ref(false)
const src = computed(() => {
  const att = props.entity.thumbnailId ?? props.entity.imageId
  return att && !failed.value ? api.items.attachmentUrl(props.entity.id, att) : null
})
</script>

<template>
  <img v-if="src" :src="src" alt="" loading="lazy" decoding="async" class="size-full object-contain" @error="failed = true">
  <div v-else class="grid size-full place-items-center">
    <LocationIcon v-if="entity.isLocation" :icon="entity.icon" :name="entity.name" :size="size === 'sm' ? 'sm' : 'lg'" />
    <Package v-else class="opacity-40" :class="size === 'sm' ? 'size-4' : 'size-10'" aria-hidden="true" />
  </div>
</template>
