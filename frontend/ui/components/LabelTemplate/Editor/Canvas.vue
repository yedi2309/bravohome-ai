<script setup lang="ts">
import { Canvas, FabricImage, Line, Rect, Textbox, type FabricObject } from 'fabric'
import {
  AlignCenter, AlignLeft, AlignRight, Barcode, Bold, Grid3x3, Image as ImageIcon, Loader2, Minus, Redo2, Save, Square,
  Trash2, Type, Undo2, ZoomIn, ZoomOut,
} from 'lucide-vue-next'
import { computed, markRaw, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { readAsDataUrl } from '../../../../adapters/browser/images'
import type { EntitySummaryResponse, LabelTemplateRequest, LabelTemplateResponse } from '../../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../../adapters/composables/use-user-api'
import {
  autofitFontSize, checkEmbeddedImage, clampFont, clampSnap, clampZoom, detectUnit, dotsPerModule, estimateModules,
  fromPx, History, PLACEHOLDERS, snap, toPx, unknownPlaceholders, type Unit,
} from '../../../../domain/labels'
import { useFormat } from '../../../lib/format'
import { notifyError, notifySuccess } from '../../../lib/notify'
import { Button } from '../../ui/button'
import { Field } from '../../ui/field'
import { Input } from '../../ui/input'
import { Select } from '../../ui/select'
import { Switch } from '../../ui/switch'
import { Textarea } from '../../ui/textarea'
import { BarcodeObject, EXTRA_PROPS, registerFabricObjects } from './fabric-objects'
import SheetLayoutPanel from './SheetLayoutPanel.vue'

/**
 * Editor visual de etiquetas (`LabelTemplate/Editor/Canvas.vue`, sección
 * 5.4.3) con Fabric.js v7: unidades mm/in a 96 DPI, zoom 25–400 %, reglas,
 * rejilla con ajuste (5–50 px), borde configurable, historial de 50 pasos,
 * Ctrl/Cmd+S, texto con 17 placeholders y autoajuste, códigos con aviso de
 * densidad, rectángulos, líneas e imágenes embebidas (≤ 512 KB). La vista
 * previa del servidor se refresca 500 ms después de cada cambio guardado.
 */
const props = defineProps<{ template: LabelTemplateResponse }>()
const emit = defineEmits<{ saved: [LabelTemplateResponse] }>()
const { t } = useI18n()
const api = useUserApi()
const { fmtLocale } = useFormat()

registerFabricObjects()

const meta = ref<LabelTemplateRequest>({
  name: props.template.name, description: props.template.description, width: props.template.width, height: props.template.height,
  dpi: props.template.dpi, outputFormat: props.template.outputFormat === 'pdf' ? 'pdf' : 'png', preset: props.template.preset,
  isShared: props.template.isShared, offsetX: props.template.offsetX, offsetY: props.template.offsetY,
  sheetLayout: props.template.sheetLayout,
})
const unit = ref<Unit>(detectUnit(fmtLocale.value))
const zoom = ref(1.5)
const showGrid = ref(true)
const gridSize = ref(10)
const border = ref({ show: true, width: 1, color: '#94a3b8' })
const el = ref<HTMLCanvasElement | null>(null)
const canvas = shallowRef<Canvas | null>(null)
const active = shallowRef<FabricObject | null>(null)
const tick = ref(0) // fuerza el refresco del panel de propiedades
const history = shallowRef<History | null>(null)
const saving = ref(false)
const dirty = ref(false)
const barcodeFormats = shallowRef<string[]>(['qr', 'code128', 'code39', 'datamatrix', 'ean13', 'ean8', 'upca'])

const widthPx = computed(() => toPx(meta.value.width ?? 50, 'mm'))
const heightPx = computed(() => toPx(meta.value.height ?? 25, 'mm'))

// --- Lienzo --------------------------------------------------------------
function serialize(): string {
  return JSON.stringify(canvas.value!.toObject(EXTRA_PROPS))
}

let restoring = false
function record() {
  if (restoring || !canvas.value) return
  history.value!.push(serialize())
  dirty.value = true
  schedulePreview()
}

async function restore(json: string) {
  restoring = true
  await canvas.value!.loadFromJSON(JSON.parse(json))
  canvas.value!.requestRenderAll()
  restoring = false
  active.value = null
  dirty.value = true
  schedulePreview()
}

function resize() {
  const c = canvas.value
  if (!c) return
  c.setZoom(zoom.value)
  c.setDimensions({ width: widthPx.value * zoom.value, height: heightPx.value * zoom.value })
  c.requestRenderAll()
}

onMounted(async () => {
  const c = markRaw(new Canvas(el.value!, { backgroundColor: '#ffffff', preserveObjectStacking: true, selection: true }))
  canvas.value = c
  const data = props.template.canvasData
  if (data && Array.isArray((data as { objects?: unknown[] }).objects)) await c.loadFromJSON(data)
  resize()
  history.value = new History(serialize())
  c.on('object:added', record)
  c.on('object:removed', record)
  c.on('object:modified', (e) => {
    applyAutofit(e.target as FabricObject)
    record()
  })
  c.on('object:moving', (e) => {
    if (!showGrid.value) return
    const o = e.target as FabricObject
    o.set({ left: snap(o.left ?? 0, gridSize.value), top: snap(o.top ?? 0, gridSize.value) })
  })
  c.on('selection:created', e => (active.value = e.selected?.[0] ?? null))
  c.on('selection:updated', e => (active.value = e.selected?.[0] ?? null))
  c.on('selection:cleared', () => (active.value = null))
  window.addEventListener('keydown', onKey)
  barcodeFormats.value = await api.labelTemplates.barcodeFormats().catch(() => barcodeFormats.value)
  void refreshPreview()
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKey)
  void canvas.value?.dispose()
  if (previewUrl.value) URL.revokeObjectURL(previewUrl.value)
})

watch([zoom, widthPx, heightPx], resize)

// --- Elementos -------------------------------------------------------------
function add(o: FabricObject) {
  const c = canvas.value!
  c.add(o)
  c.setActiveObject(o)
  c.requestRenderAll()
}

function addText() {
  add(new Textbox('{{name}}', { left: 8, top: 8, width: Math.max(40, widthPx.value - 16), fontSize: 14, fill: '#111111', fontFamily: 'sans-serif' }))
}
function addBarcode() {
  const s = Math.min(widthPx.value, heightPx.value) - 16
  add(new BarcodeObject({ left: 8, top: 8, width: s, height: s, format: 'qr', data: '{{asset_url}}' }))
}
function addRect() {
  add(new Rect({ left: 10, top: 10, width: 60, height: 30, fill: 'transparent', stroke: '#111111', strokeWidth: 1, rx: 0 }))
}
function addLine() {
  add(new Line([8, heightPx.value / 2, widthPx.value - 8, heightPx.value / 2], { stroke: '#111111', strokeWidth: 1 }))
}
async function addImage(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  ;(e.target as HTMLInputElement).value = ''
  if (!file) return
  const check = checkEmbeddedImage(file.type, file.size)
  if (check !== 'ok') {
    notifyError(t, new Error(t(check === 'type' ? 'labels.imageType' : 'labels.imageSize')))
    return
  }
  const img = await FabricImage.fromURL(await readAsDataUrl(file))
  img.scaleToWidth(Math.min(widthPx.value / 2, img.width))
  img.set({ left: 8, top: 8 })
  add(img)
}

function removeActive() {
  const c = canvas.value!
  for (const o of c.getActiveObjects()) c.remove(o)
  c.discardActiveObject()
  c.requestRenderAll()
}

function undo() {
  const s = history.value?.undo()
  if (s) void restore(s)
}
function redo() {
  const s = history.value?.redo()
  if (s) void restore(s)
}

function onKey(e: KeyboardEvent) {
  const mod = e.ctrlKey || e.metaKey
  const typing = (e.target as HTMLElement)?.closest?.('input, textarea, select') || (active.value as Textbox | null)?.isEditing
  if (mod && e.key.toLowerCase() === 's') {
    e.preventDefault()
    void save()
  }
  else if (mod && e.key.toLowerCase() === 'z' && !typing) {
    e.preventDefault()
    if (e.shiftKey) redo()
    else undo()
  }
  else if (mod && e.key.toLowerCase() === 'y' && !typing) {
    e.preventDefault()
    redo()
  }
  else if ((e.key === 'Delete' || e.key === 'Backspace') && active.value && !typing) {
    e.preventDefault()
    removeActive()
  }
}

// --- Propiedades del objeto seleccionado ----------------------------------
const kind = computed(() => {
  void tick.value
  const o = active.value
  if (!o) return null
  if (o instanceof BarcodeObject) return 'barcode'
  if (o instanceof Textbox) return 'text'
  if (o instanceof Line) return 'line'
  if (o instanceof FabricImage) return 'image'
  if (o instanceof Rect) return 'rect'
  return null
})

function set(props_: Record<string, unknown>) {
  const o = active.value
  if (!o) return
  o.set(props_)
  if (o instanceof Textbox) applyAutofit(o)
  o.setCoords()
  canvas.value!.requestRenderAll()
  tick.value++
  record()
}
function get<T>(key: string): T {
  void tick.value
  return (active.value as unknown as Record<string, T> | null)?.[key] as T
}

/** Autoajuste: mayor tamaño de fuente con el que el texto cabe en su caja. */
function applyAutofit(o: FabricObject | undefined) {
  if (!(o instanceof Textbox) || !(o as unknown as { autoFit?: boolean }).autoFit) return
  const boxH = (o as unknown as { fitHeight?: number }).fitHeight ?? o.height * (o.scaleY ?? 1)
  ;(o as unknown as { fitHeight: number }).fitHeight = boxH
  const size = autofitFontSize((s) => {
    o.set({ fontSize: s })
    o.initDimensions()
    return o.height <= boxH + 0.5 && ((o as unknown as { wordWrap?: boolean }).wordWrap !== false || o.calcTextWidth() <= o.width)
  })
  o.set({ fontSize: size })
  o.initDimensions()
}

const textWarnings = computed(() => (kind.value === 'text' ? unknownPlaceholders(get<string>('text') ?? '') : []))
const densityWarning = computed(() => {
  if (kind.value !== 'barcode') return false
  const o = active.value as BarcodeObject
  return dotsPerModule(o.width * (o.scaleX ?? 1), estimateModules(o.format, o.data), meta.value.dpi ?? 300) < 2
})

function insertPlaceholder(p?: string) {
  if (!p) return
  if (kind.value === 'text') set({ text: `${get<string>('text') ?? ''}{{${p}}}` })
  else if (kind.value === 'barcode') set({ data: `{{${p}}}` })
}

// --- Guardado y vista previa ----------------------------------------------
async function save(silent = false) {
  if (!canvas.value || saving.value) return
  saving.value = true
  try {
    const saved = await api.labelTemplates.update(props.template.id, { ...meta.value, canvasData: JSON.parse(serialize()) as Record<string, unknown> })
    dirty.value = false
    if (!silent) notifySuccess(t('common.saved'))
    emit('saved', saved)
    await refreshPreview()
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    saving.value = false
  }
}

const previewEntity = ref<string>('')
const previewOptions = shallowRef<EntitySummaryResponse[]>([])
const previewUrl = ref<string | null>(null)
const previewing = ref(false)
let previewTimer: ReturnType<typeof setTimeout> | null = null
let previewCtrl: AbortController | null = null

function schedulePreview() {
  if (previewTimer) clearTimeout(previewTimer)
  previewTimer = setTimeout(() => void save(true), 500)
}
watch(meta, schedulePreview, { deep: true })
watch(previewEntity, () => void refreshPreview())

async function refreshPreview() {
  previewCtrl?.abort()
  previewCtrl = new AbortController()
  previewing.value = true
  try {
    const blob = await api.labelTemplates.preview(props.template.id, previewEntity.value || undefined, previewCtrl.signal)
    if (previewUrl.value) URL.revokeObjectURL(previewUrl.value)
    previewUrl.value = URL.createObjectURL(blob)
  }
  catch {
    // La vista previa es informativa.
  }
  finally {
    previewing.value = false
  }
}

onMounted(async () => {
  previewOptions.value = (await api.items.list({ pageSize: 48, orderBy: 'updatedAt', orderDirection: 'desc' }).catch(() => ({ items: [] }))).items
})

// --- Reglas ----------------------------------------------------------------
const ticks = computed(() => {
  const step = unit.value === 'mm' ? 5 : 0.125
  const major = unit.value === 'mm' ? 10 : 0.5
  const mk = (sizePx: number) => {
    const max = fromPx(sizePx, unit.value)
    const out: { pos: number, label: string | null }[] = []
    for (let v = 0; v <= max + 1e-6; v += step) {
      const isMajor = Math.abs(v / major - Math.round(v / major)) < 1e-6
      out.push({ pos: toPx(v, unit.value) * zoom.value, label: isMajor ? String(Math.round(v * 100) / 100) : null })
    }
    return out
  }
  return { x: mk(widthPx.value), y: mk(heightPx.value) }
})

const sizeLabel = computed(() => `${fromPx(widthPx.value, unit.value).toFixed(unit.value === 'mm' ? 0 : 2)} × ${fromPx(heightPx.value, unit.value).toFixed(unit.value === 'mm' ? 0 : 2)} ${unit.value}`)
const dimW = computed({ get: () => Number(fromPx(widthPx.value, unit.value).toFixed(2)), set: (v: number) => { meta.value.width = fromPx(toPx(Number(v) || 1, unit.value), 'mm') } })
const dimH = computed({ get: () => Number(fromPx(heightPx.value, unit.value).toFixed(2)), set: (v: number) => { meta.value.height = fromPx(toPx(Number(v) || 1, unit.value), 'mm') } })

</script>

<template>
  <div class="grid gap-4 xl:grid-cols-[minmax(0,1fr)_20rem]">
    <div class="min-w-0 space-y-3">
      <!-- Barra de herramientas -->
      <div class="glass flex flex-wrap items-center gap-1 rounded-[24px] p-1.5" role="toolbar" :aria-label="t('labels.tools')">
        <Button variant="ghost" size="sm" @click="addText">
          <Type aria-hidden="true" /> {{ t('labels.text') }}
        </Button>
        <Button variant="ghost" size="sm" @click="addBarcode">
          <Barcode aria-hidden="true" /> {{ t('labels.barcode') }}
        </Button>
        <Button variant="ghost" size="sm" @click="addRect">
          <Square aria-hidden="true" /> {{ t('labels.rect') }}
        </Button>
        <Button variant="ghost" size="sm" @click="addLine">
          <Minus aria-hidden="true" /> {{ t('labels.line') }}
        </Button>
        <label class="liquid-glass-pill inline-flex h-8 cursor-pointer items-center gap-2 px-3.5 text-xs font-medium hover:bg-accent">
          <ImageIcon class="size-4" aria-hidden="true" /> {{ t('labels.image') }}
          <input type="file" accept="image/png,image/jpeg,image/gif" class="sr-only" @change="addImage">
        </label>
        <span class="mx-1 h-6 w-px bg-foreground/10" aria-hidden="true" />
        <Button variant="ghost" size="icon" class="size-8" :disabled="!history?.canUndo" :aria-label="t('labels.undo')" @click="undo">
          <Undo2 aria-hidden="true" />
        </Button>
        <Button variant="ghost" size="icon" class="size-8" :disabled="!history?.canRedo" :aria-label="t('labels.redo')" @click="redo">
          <Redo2 aria-hidden="true" />
        </Button>
        <Button variant="ghost" size="icon" class="size-8 text-destructive" :disabled="!active" :aria-label="t('common.delete')" @click="removeActive">
          <Trash2 aria-hidden="true" />
        </Button>
        <span class="mx-1 h-6 w-px bg-foreground/10" aria-hidden="true" />
        <Button variant="ghost" size="icon" class="size-8" :aria-label="t('labels.zoomOut')" @click="zoom = clampZoom(zoom / 1.25)">
          <ZoomOut aria-hidden="true" />
        </Button>
        <span class="w-12 text-center text-xs tabular-nums">{{ Math.round(zoom * 100) }}%</span>
        <Button variant="ghost" size="icon" class="size-8" :aria-label="t('labels.zoomIn')" @click="zoom = clampZoom(zoom * 1.25)">
          <ZoomIn aria-hidden="true" />
        </Button>
        <Button variant="ghost" size="icon" class="size-8" :class="showGrid ? 'text-primary' : ''" :aria-pressed="showGrid" :aria-label="t('labels.grid')" @click="showGrid = !showGrid">
          <Grid3x3 aria-hidden="true" />
        </Button>
        <Button class="ml-auto" size="sm" :disabled="saving" @click="save()">
          <Loader2 v-if="saving" class="animate-spin" aria-hidden="true" />
          <Save v-else aria-hidden="true" />
          {{ t('common.save') }}
        </Button>
      </div>

      <!-- Lienzo con reglas -->
      <div class="liquid-glass-surface overflow-auto p-4">
        <div class="relative inline-block pl-7 pt-6">
          <div class="absolute left-7 top-0 h-6" :style="{ width: `${widthPx * zoom}px` }" aria-hidden="true">
            <span v-for="(tk, i) in ticks.x" :key="i" class="absolute bottom-0 w-px bg-foreground/40" :style="{ left: `${tk.pos}px`, height: tk.label ? '10px' : '5px' }">
              <span v-if="tk.label" class="vibrancy absolute -top-3.5 left-0.5 text-[9px]">{{ tk.label }}</span>
            </span>
          </div>
          <div class="absolute left-0 top-6 w-7" :style="{ height: `${heightPx * zoom}px` }" aria-hidden="true">
            <span v-for="(tk, i) in ticks.y" :key="i" class="absolute right-0 h-px bg-foreground/40" :style="{ top: `${tk.pos}px`, width: tk.label ? '10px' : '5px' }">
              <span v-if="tk.label" class="vibrancy absolute -left-0.5 top-0.5 -translate-x-full text-[9px]">{{ tk.label }}</span>
            </span>
          </div>
          <div
            class="relative bg-white shadow-glass"
            :style="{
              outline: border.show ? `${border.width}px dashed ${border.color}` : 'none',
              backgroundImage: showGrid ? `linear-gradient(to right, rgba(0,0,0,.06) 1px, transparent 1px), linear-gradient(to bottom, rgba(0,0,0,.06) 1px, transparent 1px)` : 'none',
              backgroundSize: `${gridSize * zoom}px ${gridSize * zoom}px`,
            }"
          >
            <canvas ref="el" :aria-label="t('labels.canvas', { size: sizeLabel })" />
          </div>
        </div>
      </div>
      <p class="vibrancy text-xs">
        {{ t('labels.shortcuts') }} · {{ dirty ? t('labels.unsaved') : t('labels.autosaved') }}
      </p>
    </div>

    <!-- Panel lateral -->
    <aside class="space-y-4">
      <section v-if="kind" class="liquid-glass-surface space-y-3 p-4" :aria-label="t('labels.properties')">
        <h2 class="text-sm font-semibold">
          {{ t(`labels.kinds.${kind}`) }}
        </h2>
        <template v-if="kind === 'text'">
          <Textarea :model-value="get<string>('text')" :rows="3" :aria-label="t('labels.text')" @update:model-value="v => set({ text: v ?? '' })" />
          <p v-if="textWarnings.length" class="text-xs text-amber-600">
            {{ t('labels.unknownPlaceholders', { list: textWarnings.join(', ') }) }}
          </p>
          <div class="flex flex-wrap items-center gap-1">
            <Input type="number" :model-value="get<number>('fontSize')" min="6" max="72" class="h-9 w-20" :aria-label="t('labels.fontSize')" @update:model-value="v => set({ fontSize: clampFont(Number(v)) })" />
            <Button variant="ghost" size="icon" class="size-9" :class="get<string>('fontWeight') === 'bold' ? 'text-primary' : ''" :aria-pressed="get<string>('fontWeight') === 'bold'" :aria-label="t('labels.bold')" @click="set({ fontWeight: get<string>('fontWeight') === 'bold' ? 'normal' : 'bold' })">
              <Bold aria-hidden="true" />
            </Button>
            <Button v-for="a in (['left', 'center', 'right'] as const)" :key="a" variant="ghost" size="icon" class="size-9" :class="get<string>('textAlign') === a ? 'text-primary' : ''" :aria-pressed="get<string>('textAlign') === a" :aria-label="t(`labels.align.${a}`)" @click="set({ textAlign: a })">
              <AlignLeft v-if="a === 'left'" aria-hidden="true" />
              <AlignCenter v-else-if="a === 'center'" aria-hidden="true" />
              <AlignRight v-else aria-hidden="true" />
            </Button>
            <input type="color" :value="get<string>('fill') || '#111111'" class="size-9 cursor-pointer rounded-full border-0 bg-transparent" :aria-label="t('labels.color')" @input="e => set({ fill: (e.target as HTMLInputElement).value })">
          </div>
          <label class="flex items-center justify-between text-sm">{{ t('labels.wordWrap') }} <Switch :model-value="get<boolean>('wordWrap') !== false" @update:model-value="v => set({ wordWrap: v, splitByGrapheme: false })" /></label>
          <label class="flex items-center justify-between text-sm">{{ t('labels.autoFit') }} <Switch :model-value="!!get<boolean>('autoFit')" @update:model-value="v => set({ autoFit: v })" /></label>
        </template>
        <template v-else-if="kind === 'barcode'">
          <Select :model-value="get<string>('format')" :options="barcodeFormats.map(f => ({ value: f, label: f.toUpperCase() }))" :aria-label="t('labels.format')" @update:model-value="v => set({ format: v })" />
          <Input :model-value="get<string>('data')" :aria-label="t('labels.data')" maxlength="2048" @update:model-value="v => set({ data: String(v ?? '') })" />
          <p v-if="densityWarning" class="text-xs text-amber-600" role="status">
            {{ t('labels.densityWarning') }}
          </p>
        </template>
        <template v-else-if="kind === 'rect' || kind === 'line'">
          <div class="flex items-center gap-2">
            <label class="text-sm">{{ t('labels.stroke') }}</label>
            <input type="color" :value="get<string>('stroke') || '#111111'" class="size-9 cursor-pointer rounded-full border-0 bg-transparent" :aria-label="t('labels.stroke')" @input="e => set({ stroke: (e.target as HTMLInputElement).value })">
            <Input type="number" :model-value="get<number>('strokeWidth')" min="0" max="20" class="h-9 w-20" :aria-label="t('labels.strokeWidth')" @update:model-value="v => set({ strokeWidth: Math.max(0, Number(v) || 0) })" />
          </div>
          <label v-if="kind === 'rect'" class="flex items-center justify-between text-sm">{{ t('labels.filled') }}
            <Switch :model-value="get<string>('fill') !== 'transparent' && !!get<string>('fill')" @update:model-value="v => set({ fill: v ? '#111111' : 'transparent' })" />
          </label>
        </template>
        <div v-if="kind === 'text' || kind === 'barcode'">
          <Select model-value="" :options="PLACEHOLDERS.map(p => ({ value: p, label: `{{${p}}}` }))" :placeholder="t('labels.insertPlaceholder')" :aria-label="t('labels.insertPlaceholder')" @update:model-value="insertPlaceholder" />
        </div>
      </section>

      <section class="liquid-glass-surface space-y-3 p-4">
        <h2 class="text-sm font-semibold">
          {{ t('labels.preview') }}
        </h2>
        <Select v-model="previewEntity" :options="[{ value: '', label: t('labels.sampleData') }, ...previewOptions.map(e => ({ value: e.id, label: e.name }))]" :aria-label="t('labels.previewWith')" />
        <div class="grid min-h-24 place-items-center rounded-2xl bg-white p-2">
          <Loader2 v-if="previewing && !previewUrl" class="size-5 animate-spin text-black" aria-hidden="true" />
          <img v-else-if="previewUrl" :src="previewUrl" :alt="t('labels.preview')" class="max-h-56 max-w-full">
        </div>
      </section>

      <section class="liquid-glass-surface space-y-3 p-4">
        <h2 class="text-sm font-semibold">
          {{ t('labels.setup') }}
        </h2>
        <Field :label="t('common.name')" for="le-name">
          <Input id="le-name" v-model="meta.name" maxlength="255" />
        </Field>
        <div class="grid grid-cols-3 gap-2">
          <Field :label="t('labels.unit')" for="le-unit">
            <Select id="le-unit" v-model="unit" :options="[{ value: 'mm', label: 'mm' }, { value: 'in', label: 'in' }]" />
          </Field>
          <Field :label="t('labels.width')" for="le-w">
            <Input id="le-w" v-model.number="dimW" type="number" min="1" step="0.1" />
          </Field>
          <Field :label="t('labels.height')" for="le-h">
            <Input id="le-h" v-model.number="dimH" type="number" min="1" step="0.1" />
          </Field>
        </div>
        <div class="grid grid-cols-2 gap-2">
          <Field label="DPI" for="le-dpi">
            <Input id="le-dpi" v-model.number="meta.dpi" type="number" min="72" max="1200" />
          </Field>
          <Field :label="t('labels.output')" for="le-out">
            <Select id="le-out" v-model="meta.outputFormat" :options="[{ value: 'png', label: 'PNG' }, { value: 'pdf', label: 'PDF' }]" />
          </Field>
        </div>
        <div class="grid grid-cols-2 gap-2">
          <Field :label="t('labels.gridSize')" for="le-grid">
            <Input id="le-grid" :model-value="gridSize" type="number" min="5" max="50" @update:model-value="v => (gridSize = clampSnap(Number(v)))" />
          </Field>
          <Field :label="t('labels.borderWidth')" for="le-bw">
            <Input id="le-bw" v-model.number="border.width" type="number" min="0" max="10" />
          </Field>
        </div>
        <label class="flex items-center justify-between text-sm">{{ t('labels.border') }} <Switch v-model="border.show" /></label>
        <label class="flex items-center justify-between text-sm">{{ t('labels.shared') }} <Switch v-model="meta.isShared" /></label>
        <SheetLayoutPanel v-model="meta" />
      </section>
    </aside>
  </div>
</template>
