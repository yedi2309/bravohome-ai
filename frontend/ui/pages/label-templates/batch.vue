<script setup lang="ts">
import { Download, GripVertical, Plus, Printer, Trash2 } from 'lucide-vue-next'
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta, useRoute } from '#imports'
import type { EntitySummaryResponse, LabelTemplateResponse } from '../../../adapters/api/types/data-contracts'
import { useSession } from '../../../adapters/composables/use-session'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { clampCopies, move } from '../../../domain/labels'
import PageHeader from '../../components/App/PageHeader.vue'
import { Button } from '../../components/ui/button'
import { Field } from '../../components/ui/field'
import { Input } from '../../components/ui/input'
import { Select } from '../../components/ui/select'
import { Switch } from '../../components/ui/switch'
import { downloadBlob, notifyError, notifySuccess } from '../../lib/notify'

/** Impresión por lotes: arrastrar para reordenar y copias 1–100 por entidad. */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const route = useRoute()
const api = useUserApi()
const { status } = useSession()
const templates = shallowRef<LabelTemplateResponse[]>([])
const templateId = ref('')
const rows = ref<{ entity: EntitySummaryResponse, copies: number }[]>([])
const q = ref('')
const found = shallowRef<EntitySummaryResponse[]>([])
const skip = ref(0)
const cutGuide = ref(false)
const busy = ref(false)
const dragging = ref<number | null>(null)

onMounted(async () => {
  templates.value = await api.labelTemplates.list().catch(() => [])
  templateId.value = templates.value[0]?.id ?? ''
  const ids = ([] as string[]).concat((route.query.ids as string | string[] | undefined) ?? []).slice(0, 200)
  for (const id of ids) {
    const e = await api.items.get(id).catch(() => null)
    if (e) rows.value.push({ entity: e, copies: 1 })
  }
})

let timer: ReturnType<typeof setTimeout> | null = null
function search() {
  if (timer) clearTimeout(timer)
  timer = setTimeout(async () => {
    found.value = q.value.trim().length < 2 ? [] : (await api.items.list({ q: q.value.trim(), pageSize: 8 }).catch(() => ({ items: [] }))).items
  }, 250)
}
function addRow(e: EntitySummaryResponse) {
  if (!rows.value.some(r => r.entity.id === e.id)) rows.value.push({ entity: e, copies: 1 })
  q.value = ''
  found.value = []
}
function drop(i: number) {
  if (dragging.value !== null) rows.value = move(rows.value, dragging.value, i)
  dragging.value = null
}
const entityIds = computed(() => rows.value.flatMap(r => Array<string>(clampCopies(r.copies)).fill(r.entity.id)))
const total = computed(() => entityIds.value.length)

async function render(format: 'pdf' | 'png') {
  busy.value = true
  try {
    downloadBlob(await api.labelTemplates.render(templateId.value, { entityIds: entityIds.value, format, skipLabels: skip.value, showCutGuide: cutGuide.value }), `labels.${format}`)
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}
async function print() {
  busy.value = true
  try {
    await api.labelTemplates.print(templateId.value, { items: rows.value.map(r => ({ entityId: r.entity.id, copies: clampCopies(r.copies) })) })
    notifySuccess(t('labels.sentToPrinter'))
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="space-y-5">
    <PageHeader :title="t('labels.batch')" :subtitle="t('labels.batchHelp', { count: total })" />
    <section class="liquid-glass-surface grid gap-4 p-5 md:grid-cols-3">
      <Field :label="t('labels.template')" for="b-tpl">
        <Select id="b-tpl" v-model="templateId" :options="templates.map(x => ({ value: x.id, label: x.name }))" :placeholder="t('labels.noTemplates')" />
      </Field>
      <Field :label="t('labels.skip')" for="b-skip" :hint="t('labels.skipHint')">
        <Input id="b-skip" v-model.number="skip" type="number" min="0" max="500" />
      </Field>
      <label class="flex items-center justify-between self-end pb-3 text-sm font-medium">{{ t('labels.cutGuide') }} <Switch v-model="cutGuide" /></label>
    </section>

    <section class="liquid-glass-surface space-y-3 p-5">
      <div class="relative">
        <Input v-model="q" :placeholder="t('labels.addEntity')" :aria-label="t('labels.addEntity')" @update:model-value="search" />
        <ul v-if="found.length" class="liquid-glass-surface glass-selected absolute inset-x-0 top-12 z-10 p-1.5">
          <li v-for="e in found" :key="e.id">
            <button type="button" class="flex w-full items-center gap-2 rounded-2xl px-3 py-2 text-left text-sm hover:bg-foreground/5" @click="addRow(e)">
              <Plus class="size-4" aria-hidden="true" /> {{ e.name }} <span v-if="e.assetId" class="vibrancy font-mono text-xs">#{{ e.assetId }}</span>
            </button>
          </li>
        </ul>
      </div>
      <ol class="space-y-1.5">
        <li
          v-for="(r, i) in rows"
          :key="r.entity.id"
          draggable="true"
          class="glass-thin flex items-center gap-2 rounded-2xl py-1.5 pl-2 pr-1.5"
          :class="dragging === i ? 'opacity-50' : ''"
          @dragstart="dragging = i"
          @dragover.prevent
          @drop="drop(i)"
        >
          <GripVertical class="size-4 cursor-grab opacity-50" aria-hidden="true" />
          <span class="vibrancy w-6 text-xs tabular-nums">{{ i + 1 }}</span>
          <span class="min-w-0 flex-1 truncate text-sm">{{ r.entity.name }}</span>
          <Input v-model.number="r.copies" type="number" min="1" max="100" class="h-9 w-20" :aria-label="t('labels.copies')" @blur="r.copies = clampCopies(r.copies)" />
          <Button variant="ghost" size="icon" class="size-8" :aria-label="t('labels.moveUp')" :disabled="i === 0" @click="rows = move(rows, i, i - 1)">
            ↑
          </Button>
          <Button variant="ghost" size="icon" class="size-8 text-destructive" :aria-label="t('common.delete')" @click="rows.splice(i, 1)">
            <Trash2 aria-hidden="true" />
          </Button>
        </li>
        <li v-if="rows.length === 0" class="vibrancy py-6 text-center text-sm">
          {{ t('labels.batchEmpty') }}
        </li>
      </ol>
    </section>

    <div class="flex flex-wrap justify-end gap-2">
      <Button variant="glass" :disabled="busy || !templateId || !total" @click="render('png')">
        <Download aria-hidden="true" /> PNG
      </Button>
      <Button variant="glass" :disabled="busy || !templateId || !total" @click="render('pdf')">
        <Download aria-hidden="true" /> PDF
      </Button>
      <Button v-if="status?.labelPrinting" :disabled="busy || !templateId || !total" @click="print">
        <Printer aria-hidden="true" /> {{ t('labels.print') }}
      </Button>
    </div>
  </div>
</template>
