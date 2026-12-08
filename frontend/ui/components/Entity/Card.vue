<script setup lang="ts">
import { Archive, ShieldCheck } from 'lucide-vue-next'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import type { EntitySummaryResponse } from '../../../adapters/api/types/data-contracts'
import { useLocationStore } from '../../../application/stores/location-store'
import { useTagStore } from '../../../application/stores/tag-store'
import { entityPath } from '../../../domain/scan'
import { useFormat } from '../../lib/format'
import TagChip from '../Tag/Chip.vue'
import { Checkbox } from '../ui/checkbox'
import EntityThumb from './Thumb.vue'

/** Tarjeta de cristal de una entidad en la vista de rejilla. */
const props = defineProps<{ entity: EntitySummaryResponse, selectable?: boolean }>()
const selected = defineModel<boolean>('selected', { default: false })
const { t } = useI18n()
const { money } = useFormat()
const tags = useTagStore()
const locations = useLocationStore()
const loc = computed(() => (props.entity.effectiveLocationId ? locations.byId.get(props.entity.effectiveLocationId) : undefined))
const chips = computed(() => props.entity.tagIds.map(id => tags.byId.get(id)).filter(x => x !== undefined).slice(0, 3))
</script>

<template>
  <article class="liquid-glass-surface glass-press group relative flex flex-col overflow-hidden" :class="selected ? 'ring-2 ring-ring' : ''">
    <div class="relative aspect-[4/3] overflow-hidden bg-foreground/5">
      <EntityThumb :entity="entity" />
      <span v-if="entity.assetId" class="glass absolute left-2 top-2 rounded-full px-2 py-0.5 font-mono text-[11px]">#{{ entity.assetId }}</span>
      <label v-if="selectable" class="glass absolute right-2 top-2 z-10 grid size-8 place-items-center rounded-full" @click.stop>
        <Checkbox v-model="selected" :label="t('table.selectRow', { name: entity.name })" />
      </label>
    </div>
    <div class="flex flex-1 flex-col gap-1.5 p-4">
      <NuxtLink :to="entityPath(entity)" class="line-clamp-2 font-semibold leading-snug after:absolute after:inset-0 after:content-['']">
        {{ entity.name }}
      </NuxtLink>
      <p v-if="loc" class="vibrancy truncate text-xs">
        {{ loc.path.join(' › ') }}
      </p>
      <div class="mt-auto flex flex-wrap items-center gap-1 pt-1">
        <TagChip v-for="tag in chips" :key="tag.id" :name="tag.name" :color="tag.color" :icon="tag.icon" />
      </div>
      <div class="vibrancy flex items-center gap-2 text-xs">
        <span v-if="!entity.isLocation">×{{ entity.quantity }}</span>
        <span v-if="entity.purchasePrice">{{ money(entity.purchasePrice) }}</span>
        <ShieldCheck v-if="entity.insured" class="size-3.5" :aria-label="t('entity.insured')" />
        <Archive v-if="entity.archived" class="size-3.5" :aria-label="t('entity.archived')" />
      </div>
    </div>
  </article>
</template>
