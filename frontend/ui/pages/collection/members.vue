<script setup lang="ts">
import { UserMinus } from 'lucide-vue-next'
import { shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta } from '#imports'
import type { MemberResponse } from '../../../adapters/api/types/data-contracts'
import { useSession } from '../../../adapters/composables/use-session'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useCollections } from '../../../application/composables/use-collections'
import CollectionTabs from '../../components/Collection/Tabs.vue'
import { Badge } from '../../components/ui/badge'
import { Button } from '../../components/ui/button'
import { openDialog } from '../../composables/use-dialogs'
import { useLiveReload } from '../../composables/use-live-reload'
import { notifyError } from '../../lib/notify'

definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const api = useUserApi()
const { user } = useSession()
const { isOwner } = useCollections()
const members = shallowRef<MemberResponse[]>([])
async function load() {
  members.value = await api.group.members().catch(() => [])
}
useLiveReload(['group.mutation'], load)

async function remove(m: MemberResponse) {
  const ok = await openDialog('confirm', { title: t('collection.removeMember'), message: `${m.name} <${m.email}>`, destructive: true, confirm: t('common.remove') })
  if (!ok) return
  try {
    await api.group.removeMember(m.userId)
    await load()
  }
  catch (err) {
    notifyError(t, err)
  }
}
</script>

<template>
  <div>
    <CollectionTabs :title="t('collection.tabs.members')" />
    <ul class="liquid-glass-surface divide-y divide-foreground/5 p-2">
      <li v-for="m in members" :key="m.userId" class="flex items-center gap-3 px-3 py-3">
        <span class="glass-icon size-10 text-sm font-semibold">{{ m.name.slice(0, 1).toUpperCase() }}</span>
        <span class="min-w-0 flex-1">
          <span class="block truncate font-medium">{{ m.name }} <span v-if="m.userId === user?.id" class="vibrancy text-xs">({{ t('collection.you') }})</span></span>
          <span class="vibrancy block truncate text-xs">{{ m.email }}</span>
        </span>
        <Badge :variant="m.role === 'owner' ? 'default' : 'glass'">
          {{ t(`roles.${m.role === 'owner' ? 'owner' : 'member'}`) }}
        </Badge>
        <Button v-if="isOwner && m.role !== 'owner'" variant="ghost" size="icon" class="text-destructive" :aria-label="t('collection.removeMember')" @click="remove(m)">
          <UserMinus aria-hidden="true" />
        </Button>
      </li>
    </ul>
  </div>
</template>
