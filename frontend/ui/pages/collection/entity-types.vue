<script setup lang="ts">
import { MapPin, Package, Pencil, Plus, Trash2 } from 'lucide-vue-next'
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta } from '#imports'
import type { TemplateResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useEntityTypeStore } from '../../../application/stores/entity-type-store'
import type { EntityType } from '../../../domain/models'
import CollectionTabs from '../../components/Collection/Tabs.vue'
import { MDI_ICONS } from '../../components/Location/icon-map'
import { Button } from '../../components/ui/button'
import { Dialog } from '../../components/ui/dialog'
import { Field } from '../../components/ui/field'
import { Input } from '../../components/ui/input'
import { Select } from '../../components/ui/select'
import { Switch } from '../../components/ui/switch'
import { openDialog, useDialog } from '../../composables/use-dialogs'
import { notifyError } from '../../lib/notify'

/** Tipos de entidad: `isLocation` y plantilla por defecto. */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const api = useUserApi()
const store = useEntityTypeStore()
const templates = shallowRef<TemplateResponse[]>([])
onMounted(async () => {
  void store.refresh().catch(() => undefined)
  templates.value = await api.templates.list().catch(() => [])
})

const dlg = useDialog('create-entity-type')
const form = ref({ name: '', description: '', icon: '', isLocation: false, defaultTemplateId: '' as string })
watch(dlg.open, (v) => {
  const p = dlg.params.value
  if (v) form.value = { name: p?.name ?? '', description: p?.description ?? '', icon: p?.icon ?? '', isLocation: p?.isLocation ?? false, defaultTemplateId: p?.defaultTemplateId ?? '' }
})
const editingId = computed(() => dlg.params.value?.id)

async function open(ty?: EntityType) {
  await openDialog('create-entity-type', ty ? { ...ty } : undefined)
  await store.refresh().catch(() => undefined)
}
async function submit() {
  const body = { ...form.value, name: form.value.name.trim(), defaultTemplateId: form.value.defaultTemplateId || null }
  try {
    const r = editingId.value ? await api.entityTypes.update(editingId.value, body) : await api.entityTypes.create(body)
    dlg.close({ id: r.id })
  }
  catch (err) {
    notifyError(t, err)
  }
}
async function remove(ty: EntityType) {
  const ok = await openDialog('confirm', { title: t('types.deleteTitle'), message: ty.name, destructive: true, confirm: t('common.delete') })
  if (!ok) return
  await api.entityTypes.delete(ty.id).catch(err => notifyError(t, err))
  await store.refresh().catch(() => undefined)
}
</script>

<template>
  <div>
    <CollectionTabs :title="t('collection.tabs.entity-types')">
      <Button @click="open()">
        <Plus aria-hidden="true" /> {{ t('types.create') }}
      </Button>
    </CollectionTabs>
    <ul class="grid gap-3 sm:grid-cols-2">
      <li v-for="ty in store.allTypes" :key="ty.id" class="liquid-glass-surface flex items-center gap-3 p-4">
        <span class="glass-icon size-10">
          <component :is="MDI_ICONS[ty.icon] ?? (ty.isLocation ? MapPin : Package)" class="size-5" aria-hidden="true" />
        </span>
        <span class="min-w-0 flex-1">
          <span class="block truncate font-medium">{{ ty.name }}</span>
          <span class="vibrancy text-xs">{{ ty.isLocation ? t('entity.locationKind') : t('entity.item') }}<template v-if="ty.defaultTemplateId"> · {{ templates.find(x => x.id === ty.defaultTemplateId)?.name }}</template></span>
        </span>
        <Button variant="ghost" size="icon" :aria-label="t('common.edit')" @click="open(ty)">
          <Pencil aria-hidden="true" />
        </Button>
        <Button variant="ghost" size="icon" class="text-destructive" :aria-label="t('common.delete')" @click="remove(ty)">
          <Trash2 aria-hidden="true" />
        </Button>
      </li>
    </ul>
    <Dialog v-model:open="dlg.open.value" :title="editingId ? t('types.edit') : t('types.create')" size="sm">
      <form id="et-form" class="space-y-4" @submit.prevent="submit">
        <Field :label="t('common.name')" for="et-name">
          <Input id="et-name" v-model="form.name" required maxlength="255" />
        </Field>
        <Field :label="t('common.description')" for="et-desc">
          <Input id="et-desc" v-model="form.description" maxlength="1000" />
        </Field>
        <Field :label="t('common.icon')" for="et-icon">
          <Select id="et-icon" v-model="form.icon" :options="[{ value: '', label: t('common.none') }, ...Object.keys(MDI_ICONS).map(k => ({ value: k, label: k.slice(4) }))]" />
        </Field>
        <Field :label="t('types.defaultTemplate')" for="et-tpl">
          <Select id="et-tpl" v-model="form.defaultTemplateId" :options="[{ value: '', label: t('common.none') }, ...templates.map(x => ({ value: x.id, label: x.name }))]" />
        </Field>
        <label class="flex items-center justify-between text-sm font-medium">{{ t('types.isLocation') }} <Switch v-model="form.isLocation" /></label>
      </form>
      <template #footer>
        <Button variant="secondary" @click="dlg.close()">
          {{ t('common.cancel') }}
        </Button>
        <Button type="submit" form="et-form" :disabled="!form.name.trim()">
          {{ t('common.save') }}
        </Button>
      </template>
    </Dialog>
  </div>
</template>
