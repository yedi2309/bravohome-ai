<script setup lang="ts">
import { Check, Plus } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { navigateTo } from '#imports'
import { useCollections } from '../../../application/composables/use-collections'
import { openDialog, useDialog } from '../../composables/use-dialogs'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'

/** Selector de colección activa (X-Tenant). */
const { t } = useI18n()
const { open, close } = useDialog('switch-collection')
const { collections, active, select } = useCollections()

function pick(id: string) {
  select(id)
  close({ id })
  void navigateTo('/home')
}

async function create() {
  close()
  const res = await openDialog('create-collection')
  if (res) pick(res.id)
}
</script>

<template>
  <Dialog v-model:open="open" :title="t('collection.switch')" size="sm">
    <ul class="space-y-1.5">
      <li v-for="c in collections" :key="c.id">
        <button
          type="button"
          class="glass-press flex w-full items-center gap-3 rounded-2xl px-4 py-3 text-left"
          :class="c.id === active?.id ? 'glass-selected' : 'glass-thin'"
          @click="pick(c.id)"
        >
          <span class="min-w-0 flex-1">
            <span class="block truncate font-medium">{{ c.name }}</span>
            <span class="vibrancy text-xs">{{ t(`roles.${c.role === 'owner' ? 'owner' : 'member'}`) }} · {{ c.currency }}</span>
          </span>
          <Check v-if="c.id === active?.id" class="size-4 text-primary" aria-hidden="true" />
        </button>
      </li>
    </ul>
    <template #footer>
      <Button variant="glass" @click="create">
        <Plus aria-hidden="true" /> {{ t('collection.create') }}
      </Button>
    </template>
  </Dialog>
</template>
