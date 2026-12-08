<script setup lang="ts">
import { Copy, Download, FileUp, LayoutTemplate, Pencil, Plus, Printer, Trash2 } from 'lucide-vue-next'
import { ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { definePageMeta, navigateTo } from '#imports'
import type { LabelPresetResponse, LabelTemplateRequest, LabelTemplateResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { MAX_TEMPLATE_IMPORT_BYTES } from '../../../domain/labels'
import EmptyState from '../../components/App/EmptyState.vue'
import PageHeader from '../../components/App/PageHeader.vue'
import { Button } from '../../components/ui/button'
import { Dialog } from '../../components/ui/dialog'
import { Field } from '../../components/ui/field'
import { Input } from '../../components/ui/input'
import { Select } from '../../components/ui/select'
import { openDialog, useDialog } from '../../composables/use-dialogs'
import { useLiveReload } from '../../composables/use-live-reload'
import { downloadBlob, notifyError } from '../../lib/notify'

/** Galería de plantillas de etiquetas con presets e importación JSON (≤ 4 MB). */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const api = useUserApi()
const list = shallowRef<LabelTemplateResponse[]>([])
const presets = shallowRef<LabelPresetResponse[]>([])
async function load() {
  list.value = await api.labelTemplates.list().catch(() => [])
}
useLiveReload(['group.mutation'], load)

// Diálogo de creación (create-label-template).
const dlg = useDialog('create-label-template')
const name = ref('')
const preset = ref('')
async function openCreate() {
  name.value = ''
  presets.value = await api.labelTemplates.presets().catch(() => [])
  preset.value = presets.value[0]?.id ?? ''
  const r = await openDialog('create-label-template')
  if (r) await navigateTo(`/label-templates/${r.id}/edit`)
}
async function create() {
  const p = presets.value.find(x => x.id === preset.value)
  try {
    const tp = await api.labelTemplates.create({
      name: name.value.trim(), outputFormat: 'png', preset: p?.id, width: p?.width ?? 50, height: p?.height ?? 25, dpi: 300, sheetLayout: p?.sheet ?? null,
    })
    dlg.close({ id: tp.id })
  }
  catch (err) {
    notifyError(t, err)
  }
}

async function importJson(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  ;(e.target as HTMLInputElement).value = ''
  if (!file) return
  if (file.size > MAX_TEMPLATE_IMPORT_BYTES) {
    notifyError(t, new Error(t('labels.importTooLarge')))
    return
  }
  try {
    const raw = JSON.parse(await file.text()) as Partial<LabelTemplateRequest>
    if (typeof raw !== 'object' || raw === null || typeof raw.name !== 'string') throw new Error(t('labels.importInvalid'))
    const body: LabelTemplateRequest = {
      name: raw.name.slice(0, 255), description: String(raw.description ?? ''), outputFormat: raw.outputFormat === 'pdf' ? 'pdf' : 'png',
      width: Number(raw.width) || 50, height: Number(raw.height) || 25, dpi: Number(raw.dpi) || 300, preset: String(raw.preset ?? ''),
      offsetX: Number(raw.offsetX) || 0, offsetY: Number(raw.offsetY) || 0, sheetLayout: raw.sheetLayout ?? null,
      canvasData: typeof raw.canvasData === 'object' && raw.canvasData !== null ? raw.canvasData : {},
    }
    const tp = await api.labelTemplates.create(body)
    await navigateTo(`/label-templates/${tp.id}/edit`)
  }
  catch (err) {
    notifyError(t, err instanceof SyntaxError ? new Error(t('labels.importInvalid')) : err)
  }
}

function exportJson(tp: LabelTemplateResponse) {
  const { id: _id, ownerId: _o, ...rest } = tp
  downloadBlob(new Blob([JSON.stringify(rest, null, 2)], { type: 'application/json' }), `${tp.name.replace(/[^\w.-]+/g, '_')}.json`)
}

async function duplicate(tp: LabelTemplateResponse) {
  try {
    await api.labelTemplates.duplicate(tp.id)
    await load()
  }
  catch (err) {
    notifyError(t, err)
  }
}

async function remove(tp: LabelTemplateResponse) {
  const ok = await openDialog('confirm', { title: t('labels.deleteTitle'), message: tp.name, destructive: true, confirm: t('common.delete') })
  if (!ok) return
  try {
    await api.labelTemplates.delete(tp.id)
    await load()
  }
  catch (err) {
    notifyError(t, err)
  }
}
</script>

<template>
  <div>
    <PageHeader :title="t('nav.labelTemplates')" :subtitle="t('labels.subtitle')">
      <Button variant="glass" as-child>
        <NuxtLink to="/label-templates/batch">
          <Printer aria-hidden="true" /> {{ t('labels.batch') }}
        </NuxtLink>
      </Button>
      <label class="glass liquid-glass-pill inline-flex h-10 cursor-pointer items-center gap-2 px-5 text-sm font-medium">
        <FileUp class="size-4" aria-hidden="true" /> {{ t('labels.import') }}
        <input type="file" accept="application/json,.json" class="sr-only" @change="importJson">
      </label>
      <Button @click="openCreate">
        <Plus aria-hidden="true" /> {{ t('labels.create') }}
      </Button>
    </PageHeader>
    <EmptyState v-if="list.length === 0" :icon="LayoutTemplate" :title="t('labels.none')" :text="t('labels.noneHelp')" />
    <ul v-else class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
      <li v-for="tp in list" :key="tp.id" class="liquid-glass-surface flex flex-col gap-3 p-5">
        <div class="grid h-28 place-items-center rounded-2xl bg-white/70">
          <div class="rounded-md border border-dashed border-slate-400 bg-white" :style="{ width: `${Math.min(160, tp.width * 2)}px`, aspectRatio: `${tp.width} / ${tp.height}` }" />
        </div>
        <div>
          <p class="font-semibold">
            {{ tp.name }}
          </p>
          <p class="vibrancy text-xs">
            {{ tp.width }} × {{ tp.height }} mm · {{ tp.dpi }} DPI · {{ tp.outputFormat.toUpperCase() }}
          </p>
        </div>
        <div class="mt-auto flex flex-wrap gap-1">
          <Button size="sm" as-child>
            <NuxtLink :to="`/label-templates/${tp.id}/edit`">
              <Pencil aria-hidden="true" /> {{ t('common.edit') }}
            </NuxtLink>
          </Button>
          <Button variant="ghost" size="icon" class="size-8" :aria-label="t('entity.duplicate')" @click="duplicate(tp)">
            <Copy aria-hidden="true" />
          </Button>
          <Button variant="ghost" size="icon" class="size-8" :aria-label="t('common.export')" @click="exportJson(tp)">
            <Download aria-hidden="true" />
          </Button>
          <Button variant="ghost" size="icon" class="size-8 text-destructive" :aria-label="t('common.delete')" @click="remove(tp)">
            <Trash2 aria-hidden="true" />
          </Button>
        </div>
      </li>
    </ul>

    <Dialog v-model:open="dlg.open.value" :title="t('labels.create')" size="sm">
      <form id="lt-create" class="space-y-4" @submit.prevent="create">
        <Field :label="t('common.name')" for="lt-name">
          <Input id="lt-name" v-model="name" required maxlength="255" />
        </Field>
        <Field :label="t('labels.preset')" for="lt-preset">
          <Select id="lt-preset" v-model="preset" :options="[{ value: '', label: t('labels.custom') }, ...presets.map(p => ({ value: p.id, label: `${p.brand} ${p.name} (${p.width}×${p.height} mm)` }))]" />
        </Field>
      </form>
      <template #footer>
        <Button variant="secondary" @click="dlg.close()">
          {{ t('common.cancel') }}
        </Button>
        <Button type="submit" form="lt-create" :disabled="!name.trim()">
          {{ t('common.create') }}
        </Button>
      </template>
    </Dialog>
  </div>
</template>
