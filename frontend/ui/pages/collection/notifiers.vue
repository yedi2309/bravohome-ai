<script setup lang="ts">
import { BellRing, Plus, Send, Trash2 } from 'lucide-vue-next'
import { ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta } from '#imports'
import type { NotifierResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import CollectionTabs from '../../components/Collection/Tabs.vue'
import { Button } from '../../components/ui/button'
import { Dialog } from '../../components/ui/dialog'
import { Field } from '../../components/ui/field'
import { Input } from '../../components/ui/input'
import { Switch } from '../../components/ui/switch'
import { openDialog, useDialog } from '../../composables/use-dialogs'
import { useLiveReload } from '../../composables/use-live-reload'
import { notifyError, notifySuccess } from '../../lib/notify'

/**
 * Notificadores Shoutrrr (avisos de mantenimiento a las 08:00). La URL
 * contiene credenciales: el backend la devuelve enmascarada y la prueba
 * pasa por su guardia SSRF.
 */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const api = useUserApi()
const list = shallowRef<NotifierResponse[]>([])
async function load() {
  list.value = await api.notifiers.list().catch(() => [])
}
useLiveReload(['group.mutation'], load)

const dlg = useDialog('create-notifier')
const form = ref({ name: '', url: '', isActive: true })
const testing = ref(false)
async function create() {
  form.value = { name: '', url: '', isActive: true }
  await openDialog('create-notifier')
  await load()
}
async function submit() {
  try {
    const n = await api.notifiers.create(form.value)
    dlg.close({ id: n.id })
  }
  catch (err) {
    notifyError(t, err)
  }
}
async function test(url: string) {
  testing.value = true
  try {
    await api.notifiers.test({ url })
    notifySuccess(t('notifiers.testSent'))
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    testing.value = false
  }
}
async function toggle(n: NotifierResponse, isActive: boolean) {
  try {
    await api.notifiers.update(n.id, { name: n.name, isActive })
    await load()
  }
  catch (err) {
    notifyError(t, err)
  }
}
async function remove(n: NotifierResponse) {
  const ok = await openDialog('confirm', { title: t('notifiers.deleteTitle'), message: n.name, destructive: true, confirm: t('common.delete') })
  if (!ok) return
  await api.notifiers.delete(n.id).catch(err => notifyError(t, err))
  await load()
}
</script>

<template>
  <div>
    <CollectionTabs :title="t('collection.tabs.notifiers')" :subtitle="t('notifiers.subtitle')">
      <Button @click="create">
        <Plus aria-hidden="true" /> {{ t('notifiers.create') }}
      </Button>
    </CollectionTabs>
    <ul class="space-y-2">
      <li v-for="n in list" :key="n.id" class="liquid-glass-surface flex flex-wrap items-center gap-3 p-4">
        <BellRing class="size-5 opacity-70" aria-hidden="true" />
        <span class="min-w-0 flex-1">
          <span class="block font-medium">{{ n.name }}</span>
          <span class="vibrancy block truncate font-mono text-xs">{{ n.url }}</span>
        </span>
        <Switch :model-value="n.isActive" :label="t('notifiers.active')" @update:model-value="(v: boolean) => toggle(n, v)" />
        <Button variant="ghost" size="icon" class="text-destructive" :aria-label="t('common.delete')" @click="remove(n)">
          <Trash2 aria-hidden="true" />
        </Button>
      </li>
      <li v-if="list.length === 0" class="vibrancy py-8 text-center text-sm">
        {{ t('notifiers.none') }}
      </li>
    </ul>
    <Dialog v-model:open="dlg.open.value" :title="t('notifiers.create')" :description="t('notifiers.help')" size="md">
      <form id="nt-form" class="space-y-4" @submit.prevent="submit">
        <Field :label="t('common.name')" for="nt-name">
          <Input id="nt-name" v-model="form.name" required maxlength="255" />
        </Field>
        <Field :label="t('notifiers.url')" for="nt-url" hint="ntfy://ntfy.sh/topic · discord://token@id · smtp://…">
          <Input id="nt-url" v-model="form.url" required maxlength="2048" autocomplete="off" spellcheck="false" />
        </Field>
        <label class="flex items-center justify-between text-sm font-medium">{{ t('notifiers.active') }} <Switch v-model="form.isActive" /></label>
      </form>
      <template #footer>
        <Button variant="glass" :disabled="!form.url || testing" @click="test(form.url)">
          <Send aria-hidden="true" /> {{ t('notifiers.test') }}
        </Button>
        <Button type="submit" form="nt-form" :disabled="!form.name.trim() || !form.url.trim()">
          {{ t('common.create') }}
        </Button>
      </template>
    </Dialog>
  </div>
</template>
