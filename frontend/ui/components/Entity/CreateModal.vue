<script setup lang="ts">
import { Barcode, Camera, FileStack, Keyboard, Loader2, Plus, Sparkles } from 'lucide-vue-next'
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { navigateTo } from '#imports'
import { dataUrlToBlob } from '../../../adapters/browser/images'
import { toUpdateRequest } from '../../../adapters/api/mappers'
import type { FieldRequest } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useEntityTypeStore } from '../../../application/stores/entity-type-store'
import { useLocationStore } from '../../../application/stores/location-store'
import { useTagStore } from '../../../application/stores/tag-store'
import { matchLocationIcon } from '../../../domain/location-icons'
import { fold } from '../../../domain/tree-state'
import { openDialog, useDialog, type ProductDraft } from '../../composables/use-dialogs'
import { notifyError, notifySuccess } from '../../lib/notify'
import LocationSelect from '../Location/Select.vue'
import TagMultiSelect from '../Tag/MultiSelect.vue'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Field } from '../ui/field'
import { Input } from '../ui/input'
import { Select } from '../ui/select'
import { Textarea } from '../ui/textarea'
import AILookupPanel from './AILookupPanel.vue'
import ApplyTemplateDialog from './ApplyTemplateDialog.vue'
import PhotoUploader from './PhotoUploader.vue'
import PictureLookupPanel from './PictureLookupPanel.vue'
import { makePhoto, type PendingPhoto } from './photos'

/**
 * Modal de creación de entidades (`Entity/CreateModal.vue`, sección 5.4.1).
 * Una instancia sirve `create-item` y otra `create-location`. Barra de
 * acciones: Picture to AI, Get info with AI, aplicar plantilla, escanear e
 * introducir código. Las propuestas solo rellenan el formulario: el usuario
 * las revisa antes de "Crear" (la IA nunca escribe por su cuenta).
 */
const props = defineProps<{ kind: 'item' | 'location' }>()
const { t } = useI18n()
const api = useUserApi()
const types = useEntityTypeStore()
const locations = useLocationStore()
const tags = useTagStore()
const dialog = useDialog(props.kind === 'item' ? 'create-item' : 'create-location')
const { open } = dialog

interface Form {
  name: string
  description: string
  entityTypeId: string
  parentId: string | null
  quantity: number
  tagIds: string[]
  manufacturer: string
  modelNumber: string
  purchaseFrom: string
  purchasePrice: number | null
}

const empty = (): Form => ({
  name: '', description: '', entityTypeId: '', parentId: null, quantity: 1, tagIds: [], manufacturer: '',
  modelNumber: '', purchaseFrom: '', purchasePrice: null,
})
const form = ref<Form>(empty())
const photos = ref<PendingPhoto[]>([])
const fields = shallowRef<FieldRequest[]>([])
const barcode = ref('')
const busy = ref(false)
const pendingTags = ref<string[]>([])
const tagSelect = ref<{ addNames: (names: readonly string[]) => Promise<void> } | null>(null)

/**
 * Crea (o reutiliza) las etiquetas que la IA propuso y no existían. Solo se
 * llama al pulsar el botón: la propuesta no escribe nada por sí sola.
 */
async function acceptTags(names: readonly string[]) {
  pendingTags.value = pendingTags.value.filter(n => !names.includes(n))
  await tagSelect.value?.addNames(names)
}

const typeOptions = computed(() => (props.kind === 'item' ? types.itemTypes : types.locationTypes).map(x => ({ value: x.id, label: x.name })))

watch(open, async (v) => {
  if (!v) return
  form.value = empty()
  photos.value = []
  fields.value = []
  barcode.value = ''
  pendingTags.value = []
  await Promise.all([types.ensure(), locations.ensure(), tags.ensure()]).catch(() => undefined)
  form.value.entityTypeId = typeOptions.value[0]?.value ?? ''
  const p = dialog.params.value
  if (p && 'parentId' in p && p.parentId) form.value.parentId = p.parentId
  if (props.kind === 'item') {
    const ip = p as { templateId?: string | null, draft?: ProductDraft } | undefined
    if (ip?.templateId) await applyTemplate(ip.templateId)
    if (ip?.draft) applyDraft(ip.draft)
  }
})

/** Rellena el formulario con una propuesta (IA o código de barras). */
function applyDraft(d: ProductDraft) {
  const f = form.value
  if (d.name) f.name = d.name.slice(0, 255)
  if (d.description) f.description = d.description.slice(0, 1000)
  if (d.manufacturer) f.manufacturer = d.manufacturer
  if (d.modelNumber) f.modelNumber = d.modelNumber
  if (d.purchaseFrom) f.purchaseFrom = d.purchaseFrom
  if (d.purchasePrice !== undefined && d.purchasePrice !== null) f.purchasePrice = d.purchasePrice
  if (d.barcode) barcode.value = d.barcode
  if (d.tags?.length) {
    const byName = new Map(tags.allTags.map(x => [fold(x.name), x.id]))
    const known = d.tags.map(n => byName.get(fold(n))).filter((x): x is string => x !== undefined)
    f.tagIds = [...new Set([...f.tagIds, ...known])]
    pendingTags.value = d.tags.filter(n => !byName.has(fold(n))).slice(0, 10)
  }
  if (d.imageBase64?.startsWith('data:image/')) {
    try {
      photos.value = [...photos.value, makePhoto(dataUrlToBlob(d.imageBase64), !photos.value.some(p => p.primary))]
    }
    catch {
      // Imagen inválida: se ignora.
    }
  }
}

async function applyTemplate(id: string) {
  try {
    const tp = await api.templates.get(id)
    const f = form.value
    f.name = tp.defaultName || f.name
    f.description = tp.defaultDescription || f.description
    f.manufacturer = tp.defaultManufacturer || f.manufacturer
    f.modelNumber = tp.defaultModelNumber || f.modelNumber
    if (tp.defaultQuantity > 0) f.quantity = tp.defaultQuantity
    if (tp.defaultLocationId) f.parentId = tp.defaultLocationId
    f.tagIds = [...new Set([...f.tagIds, ...tp.defaultTagIds])]
    fields.value = tp.fields.map(x => ({
      name: x.name, description: x.description, type: (['text', 'number', 'boolean', 'time'] as const).find(k => k === x.type) ?? 'text',
      textValue: x.textValue, numberValue: x.numberValue, booleanValue: x.booleanValue, timeValue: x.timeValue,
    }))
  }
  catch (err) {
    notifyError(t, err)
  }
}

async function ai(kind: 'ai-lookup' | 'picture-lookup') {
  const d = kind === 'ai-lookup' ? await openDialog('ai-lookup', { prompt: form.value.name }) : await openDialog('picture-lookup')
  if (d) applyDraft(d)
}

async function template() {
  const r = await openDialog('apply-template')
  if (r) await applyTemplate(r.templateId)
}

async function scan() {
  const r = await openDialog('scanner', { mode: 'barcode' })
  if (!r) return
  const d = /^\d{8,14}$/.test(r.text) ? await openDialog('product-results', { barcode: r.text }) : undefined
  applyDraft(d ?? { barcode: r.text })
}

async function enterBarcode() {
  const d = await openDialog('barcode-entry')
  if (d) applyDraft(d)
}

async function submit(another: boolean) {
  const f = form.value
  if (!f.name.trim()) return
  busy.value = true
  try {
    const icon = props.kind === 'location' ? matchLocationIcon(f.name) ?? '' : ''
    const created = await api.items.create({
      name: f.name.trim(), description: f.description, entityTypeId: f.entityTypeId || undefined, parentId: f.parentId,
      quantity: props.kind === 'item' ? f.quantity : 1, tagIds: f.tagIds, manufacturer: f.manufacturer,
      modelNumber: f.modelNumber, purchaseFrom: f.purchaseFrom, purchasePrice: f.purchasePrice ?? undefined, icon,
    })
    // Campos de plantilla y código de barras: segundo paso con la entidad completa.
    const extra: FieldRequest[] = [...fields.value]
    if (barcode.value) extra.push({ name: 'Barcode', type: 'text', textValue: barcode.value })
    if (extra.length) {
      const full = await api.items.get(created.id)
      await api.items.update(created.id, { ...toUpdateRequest(full), fields: [...toUpdateRequest(full).fields ?? [], ...extra] })
    }
    // Fotos en serie (SQLite admite un escritor a la vez).
    const ordered = [...photos.value].sort((a, b) => Number(b.primary) - Number(a.primary))
    for (const p of ordered) {
      await api.items.uploadAttachment(created.id, p.file, { type: 'photo', primary: p.primary, name: `${created.name}.jpg` })
    }
    if (props.kind === 'location') void locations.refresh()
    notifySuccess(t('entity.created', { name: created.name }))
    if (another) {
      const keep = { parentId: f.parentId, entityTypeId: f.entityTypeId, tagIds: f.tagIds }
      form.value = { ...empty(), ...keep }
      photos.value = []
      fields.value = []
      barcode.value = ''
    }
    else {
      dialog.close({ id: created.id })
      void navigateTo(props.kind === 'item' ? `/item/${created.id}` : `/location/${created.id}`)
    }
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
  <Dialog v-model:open="open" :title="kind === 'item' ? t('actions.createItem') : t('actions.createLocation')" size="lg">
    <div v-if="kind === 'item'" class="-mx-1 mb-4 flex gap-2 overflow-x-auto px-1 pb-1" role="toolbar" :aria-label="t('entity.assist')">
      <Button variant="glass" size="sm" @click="ai('picture-lookup')">
        <Camera aria-hidden="true" /> {{ t('ai.pictureTitle') }}
      </Button>
      <Button variant="glass" size="sm" @click="ai('ai-lookup')">
        <Sparkles aria-hidden="true" /> {{ t('ai.lookupTitle') }}
      </Button>
      <Button variant="glass" size="sm" @click="template">
        <FileStack aria-hidden="true" /> {{ t('template.apply') }}
      </Button>
      <Button variant="glass" size="sm" @click="scan">
        <Barcode aria-hidden="true" /> {{ t('scanner.scanCode') }}
      </Button>
      <Button variant="glass" size="sm" @click="enterBarcode">
        <Keyboard aria-hidden="true" /> {{ t('barcode.title') }}
      </Button>
    </div>

    <form :id="`create-${kind}`" class="grid gap-4 sm:grid-cols-2" @submit.prevent="submit(false)">
      <Field :label="t('common.name')" :for="`${kind}-name`" class="sm:col-span-2">
        <Input :id="`${kind}-name`" v-model="form.name" required maxlength="255" autocomplete="off" data-testid="create-name" />
      </Field>
      <Field :label="kind === 'item' ? t('entity.location') : t('location.parent')" :for="`${kind}-parent`">
        <LocationSelect :id="`${kind}-parent`" v-model="form.parentId" clearable />
      </Field>
      <Field :label="t('entity.type')" :for="`${kind}-type`">
        <Select :id="`${kind}-type`" v-model="form.entityTypeId" :options="typeOptions" />
      </Field>
      <template v-if="kind === 'item'">
        <Field :label="t('entity.quantity')" :for="`${kind}-qty`">
          <Input :id="`${kind}-qty`" v-model.number="form.quantity" type="number" min="0" step="1" />
        </Field>
        <Field :label="t('entity.purchasePrice')" :for="`${kind}-price`">
          <Input :id="`${kind}-price`" v-model.number="form.purchasePrice" type="number" min="0" step="0.01" />
        </Field>
        <Field :label="t('entity.manufacturer')" :for="`${kind}-mfr`">
          <Input :id="`${kind}-mfr`" v-model="form.manufacturer" maxlength="255" />
        </Field>
        <Field :label="t('entity.modelNumber')" :for="`${kind}-model`">
          <Input :id="`${kind}-model`" v-model="form.modelNumber" maxlength="255" />
        </Field>
        <Field :label="t('entity.purchaseFrom')" :for="`${kind}-from`">
          <Input :id="`${kind}-from`" v-model="form.purchaseFrom" maxlength="255" />
        </Field>
        <Field v-if="barcode" :label="t('barcode.code')" :for="`${kind}-barcode`">
          <Input :id="`${kind}-barcode`" v-model="barcode" maxlength="64" />
        </Field>
      </template>
      <Field :label="t('nav.tags')" :for="`${kind}-tags`" class="sm:col-span-2">
        <TagMultiSelect :id="`${kind}-tags`" ref="tagSelect" v-model="form.tagIds" />
        <div v-if="pendingTags.length" class="mt-2 flex flex-wrap items-center gap-1.5 px-1" data-testid="ai-new-tags">
          <span class="vibrancy text-xs">{{ t('ai.newTags') }}</span>
          <button v-for="n in pendingTags" :key="n" type="button" class="glass-thin glass-press inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-medium" :aria-label="t('ai.addTag', { tag: n })" @click="acceptTags([n])">
            <Plus class="size-3" aria-hidden="true" /> {{ n }}
          </button>
          <button v-if="pendingTags.length > 1" type="button" class="px-1.5 text-xs font-medium text-primary hover:underline" @click="acceptTags([...pendingTags])">
            {{ t('ai.addAllTags') }}
          </button>
        </div>
      </Field>
      <Field :label="t('common.description')" :for="`${kind}-desc`" class="sm:col-span-2">
        <Textarea :id="`${kind}-desc`" v-model="form.description" :rows="3" maxlength="1000" />
      </Field>
      <p v-if="fields.length" class="vibrancy text-xs sm:col-span-2">
        {{ t('template.fieldsApplied', { count: fields.length }) }}
      </p>
      <div class="sm:col-span-2">
        <span class="mb-1.5 block px-1 text-sm font-medium">{{ t('photos.title') }}</span>
        <PhotoUploader v-model="photos" input-id="photo-uploader" />
      </div>
    </form>

    <template #footer>
      <Button variant="secondary" @click="dialog.close()">
        {{ t('common.cancel') }}
      </Button>
      <Button variant="glass" :disabled="busy || !form.name.trim()" @click="submit(true)">
        {{ t('entity.createAndAnother') }}
      </Button>
      <Button type="submit" :form="`create-${kind}`" :disabled="busy || !form.name.trim()" data-testid="create-submit">
        <Loader2 v-if="busy" class="animate-spin" aria-hidden="true" />
        {{ t('common.create') }}
      </Button>
    </template>
  </Dialog>

  <template v-if="kind === 'item'">
    <AILookupPanel />
    <PictureLookupPanel />
    <ApplyTemplateDialog />
  </template>
</template>
