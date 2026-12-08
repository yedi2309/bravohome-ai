<script setup lang="ts">
import { ChevronLeft, ChevronRight } from 'lucide-vue-next'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { PAGE_SIZES, type PageSize } from '../../../../domain/preferences'
import { Button } from '../button'
import { Select } from '../select'

/** Paginación 12/24/48/96 (sección 5.4.2). */
const props = defineProps<{ total: number }>()
const page = defineModel<number>('page', { default: 1 })
const size = defineModel<PageSize>('size', { default: 24 })
const { t } = useI18n()
const pages = computed(() => Math.max(1, Math.ceil(props.total / size.value)))
</script>

<template>
  <nav class="flex flex-wrap items-center justify-between gap-3" :aria-label="t('table.pagination')">
    <p class="vibrancy text-sm">
      {{ t('table.total', { count: total }) }}
    </p>
    <div class="flex items-center gap-2">
      <Select v-model="size" :options="PAGE_SIZES.map(s => ({ value: s, label: t('table.perPage', { n: s }) }))" class="w-36" />
      <Button variant="glass" size="icon" :disabled="page <= 1" :aria-label="t('table.prev')" @click="page = page - 1">
        <ChevronLeft aria-hidden="true" />
      </Button>
      <span class="min-w-16 text-center text-sm tabular-nums">{{ page }} / {{ pages }}</span>
      <Button variant="glass" size="icon" :disabled="page >= pages" :aria-label="t('table.next')" @click="page = page + 1">
        <ChevronRight aria-hidden="true" />
      </Button>
    </div>
  </nav>
</template>
