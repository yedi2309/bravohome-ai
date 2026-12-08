<script setup lang="ts">
import { Copy, Plus, Trash2 } from 'lucide-vue-next'
import { ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta } from '#imports'
import type { InvitationResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useCollections } from '../../../application/composables/use-collections'
import CollectionTabs from '../../components/Collection/Tabs.vue'
import { Button } from '../../components/ui/button'
import { Dialog } from '../../components/ui/dialog'
import { Field } from '../../components/ui/field'
import { Input } from '../../components/ui/input'
import { openDialog, useDialog } from '../../composables/use-dialogs'
import { useLiveReload } from '../../composables/use-live-reload'
import { useFormat } from '../../lib/format'
import { notifyError, notifySuccess } from '../../lib/notify'

/** Invitaciones: el enlace con el token solo se muestra al crearla. */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const api = useUserApi()
const { isOwner } = useCollections()
const { date } = useFormat()
const list = shallowRef<InvitationResponse[]>([])
async function load() {
  list.value = isOwner.value ? await api.group.invitations().catch(() => []) : []
}
useLiveReload(['group.mutation'], load)

const dlg = useDialog('create-invite')
const uses = ref(1)
const days = ref(7)
const link = ref<string | null>(null)
async function create() {
  link.value = null
  uses.value = 1
  days.value = 7
  await openDialog('create-invite')
  link.value = null
  await load()
}
async function submit() {
  try {
    const expiresAt = new Date(Date.now() + Math.min(90, Math.max(1, days.value)) * 86400_000).toISOString()
    const inv = await api.group.createInvitation({ uses: Math.min(100, Math.max(1, uses.value)), expiresAt })
    link.value = `${location.origin}/?token=${encodeURIComponent(inv.token)}`
  }
  catch (err) {
    notifyError(t, err)
  }
}
async function copy() {
  if (link.value) await navigator.clipboard.writeText(link.value).catch(() => undefined)
  notifySuccess(t('common.copied'))
}
async function remove(inv: InvitationResponse) {
  try {
    await api.group.deleteInvitation(inv.id)
    await load()
  }
  catch (err) {
    notifyError(t, err)
  }
}
</script>

<template>
  <div>
    <CollectionTabs :title="t('collection.tabs.invites')">
      <Button v-if="isOwner" @click="create">
        <Plus aria-hidden="true" /> {{ t('collection.newInvite') }}
      </Button>
    </CollectionTabs>
    <p v-if="!isOwner" class="vibrancy text-sm">
      {{ t('collection.ownerOnly') }}
    </p>
    <ul v-else class="liquid-glass-surface divide-y divide-foreground/5 p-2">
      <li v-for="inv in list" :key="inv.id" class="flex items-center gap-3 px-3 py-3 text-sm">
        <span class="min-w-0 flex-1">{{ t('collection.inviteMeta', { uses: inv.uses, date: date(inv.expiresAt) }) }}</span>
        <Button variant="ghost" size="icon" class="text-destructive" :aria-label="t('common.delete')" @click="remove(inv)">
          <Trash2 aria-hidden="true" />
        </Button>
      </li>
      <li v-if="list.length === 0" class="vibrancy px-3 py-6 text-center text-sm">
        {{ t('collection.noInvites') }}
      </li>
    </ul>
    <Dialog v-model:open="dlg.open.value" :title="t('collection.newInvite')" size="sm">
      <div v-if="link" class="space-y-3">
        <p class="text-sm">
          {{ t('collection.inviteOnce') }}
        </p>
        <code class="glass-thin block break-all rounded-2xl p-3 font-mono text-xs">{{ link }}</code>
        <Button class="w-full" @click="copy">
          <Copy aria-hidden="true" /> {{ t('common.copy') }}
        </Button>
      </div>
      <form v-else id="inv-form" class="grid grid-cols-2 gap-3" @submit.prevent="submit">
        <Field :label="t('collection.uses')" for="inv-uses">
          <Input id="inv-uses" v-model.number="uses" type="number" min="1" max="100" />
        </Field>
        <Field :label="t('collection.days')" for="inv-days">
          <Input id="inv-days" v-model.number="days" type="number" min="1" max="90" />
        </Field>
      </form>
      <template #footer>
        <Button variant="secondary" @click="dlg.close()">
          {{ link ? t('common.close') : t('common.cancel') }}
        </Button>
        <Button v-if="!link" type="submit" form="inv-form">
          {{ t('common.create') }}
        </Button>
      </template>
    </Dialog>
  </div>
</template>
