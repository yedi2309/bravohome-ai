<script setup lang="ts">
import { ChevronRight } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import type { PathItemResponse } from '../../../adapters/api/types/data-contracts'
import { entityPath } from '../../../domain/scan'

defineProps<{ path: readonly PathItemResponse[] }>()
const { t } = useI18n()
</script>

<template>
  <nav :aria-label="t('a11y.breadcrumbs')" class="vibrancy flex flex-wrap items-center gap-1 text-sm">
    <NuxtLink to="/locations" class="hover:text-foreground hover:underline">
      {{ t('nav.locations') }}
    </NuxtLink>
    <template v-for="(p, i) in path" :key="p.id">
      <ChevronRight class="size-3.5" aria-hidden="true" />
      <NuxtLink v-if="i < path.length - 1" :to="entityPath(p)" class="hover:text-foreground hover:underline">
        {{ p.name }}
      </NuxtLink>
      <span v-else aria-current="page" class="text-foreground">{{ p.name }}</span>
    </template>
  </nav>
</template>
