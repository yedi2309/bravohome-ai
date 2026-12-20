<script setup lang="ts">
import { Camera, ImageDown, Loader2, Save, Sparkles } from 'lucide-vue-next'
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { navigateTo } from '#imports'
import { toUpdateRequest } from '../../../adapters/api/mappers'
import { dataUrlToBlob } from '../../../adapters/browser/images'
import type { EntityResponse, EntityUpdateRequest } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useEntityTypeStore } from '../../../application/stores/entity-type-store'
import { useLocationStore } from '../../../application/stores/location-store'
import { useTagStore } from '../../../application/stores/tag-store'
import { entityPath } from '../../../domain/scan'
import { openDialog, type ProductDraft } from '../../composables/use-dialogs'
import { notifyError, notifySuccess } from '../../lib/notify'
import LocationIcon from '../Location/Icon.vue'
import LocationSelect from '../Location/Select.vue'
import TagMultiSelect from '../Tag/MultiSelect.vue'
import { Button } from '../ui/button'
import { Field } from '../ui/field'
import { Input } from '../ui/input'
import { Select } from '../ui/select'
import { Switch } from '../ui/switch'
import { Textarea } from '../ui/textarea'
import { applyDraftFields } from './ai-draft'
import AiTagSuggestions from './AiTagSuggestions.vue'
import FieldsEditor from './FieldsEditor.vue'
import PhotoUploader from './PhotoUploader.vue'
import { makePhoto, withDataUrlPhotos, type PendingPhoto } from './photos'

/**
 * Edición completa de una entidad (PUT). En ubicaciones incluye el selector
 * de icono de cristal; el tipo permite convertir Artículo <-> Ubicación.
 * En artículos ofrece los mismos asistentes de IA que el alta: la propuesta
 * solo rellena el formulario y nada se guarda hasta pulsar «Guardar».
 */
const props = defineProps<{ entity: EntityResponse }>()
const emit = defineEmits<{ saved: [] }>()
const { t } = useI18n()
const api = useUserApi()
const types = useEntityTypeStore()
const locations = useLocationStore()
const tags = useTagStore()
const form = ref<EntityUpdateRequest>(toUpdateRequest(props.entity))
const busy = ref(false)
/** Fotos que trae la IA: se suben al guardar, no antes. */
const photos = ref<PendingPhoto[]>([])
const pendingTags = ref<string[]>([])
const tagSelect = ref<{ addNames: (names: readonly string[]) => Promise<void> } | null>(null)
const aiApplied = ref(false)

watch(() => props.entity, (e) => {
  form.value = toUpdateRequest(e)
  photos.value = []
  pendingTags.value = []
  aiApplied.value = false
})
onMounted(() => void Promise.all([types.ensure(), locations.ensure(), tags.ensure()]).catch(() => undefined))

/** Abre «Foto a IA» u «Obtener info con IA» y vuelca la propuesta en el formulario. */
async function ai(kind: 'ai-lookup' | 'picture-lookup') {
  const d: ProductDraft | undefined = kind === 'ai-lookup'
    ? await openDialog('ai-lookup', { prompt: [form.value.manufacturer, form.value.name, form.value.modelNumber].filter(Boolean).join(' ') })
    : await openDialog('picture-lookup')
  if (!d) return
  await tags.ensure().catch(() => undefined)
  const unknownTags = applyDraftFields(form.value, d, tags.allTags)
  if (d.tags?.length) pendingTags.value = unknownTags
  if (d.imageBase64?.startsWith('data:image/')) {
    try {
      const hasPrimary = props.entity.attachments.some(a => a.type === 'photo' && a.primary) || photos.value.some(p => p.primary)
      photos.value = [...photos.value, makePhoto(dataUrlToBlob(d.imageBase64), !hasPrimary)]
    }
    catch {
      // Imagen inválida: se ignora.
    }
  }
  aiApplied.value = true
}

/** «Buscar fotos»: las elegidas se suben al guardar. */
async function findPhotos() {
  const f = form.value
  const urls = await openDialog('image-search', { query: [f.manufacturer, f.name, f.modelNumber].filter(Boolean).join(' ') })
  if (!urls?.length) return
  const hasPrimary = props.entity.attachments.some(a => a.type === 'photo' && a.primary)
  photos.value = withDataUrlPhotos(photos.value, urls, hasPrimary, dataUrlToBlob)
}

async function acceptTags(names: readonly string[]) {
  pendingTags.value = pendingTags.value.filter(n => !names.includes(n))
  await tagSelect.value?.addNames(names)
}

const isLocation = computed(() => types.byId.get(form.value.entityTypeId ?? '')?.isLocation ?? props.entity.isLocation)
const typeOptions = computed(() => [
  ...types.itemTypes.map(x => ({ value: x.id, label: `${t('entity.item')} · ${x.name}` })),
  ...types.locationTypes.map(x => ({ value: x.id, label: `${t('entity.locationKind')} · ${x.name}` })),
])
const parent = computed({ get: () => form.value.parentId ?? null, set: (v: string | null) => { form.value.parentId = v } })
const override = computed({ get: () => form.value.locationId ?? null, set: (v: string | null) => { form.value.locationId = v } })
const tagIds = computed({ get: () => form.value.tagIds ?? [], set: (v: string[]) => { form.value.tagIds = v } })

async function pickIcon() {
  const r = await openDialog('location-icon-picker', { name: form.value.name, icon: form.value.icon ?? '' })
  if (r) form.value.icon = r.icon
}

async function save() {
  if (!form.value.name.trim()) return
  if (isLocation.value !== props.entity.isLocation) {
    const ok = await openDialog('confirm', {
      title: t('entity.convertTitle'),
      message: isLocation.value ? t('entity.convertToLocation') : t('entity.convertToItem'),
    })
    if (!ok) return
  }
  busy.value = true
  try {
    const body = { ...form.value, name: form.value.name.trim(), fields: (form.value.fields ?? []).filter(f => f.name.trim()) }
    const saved = await api.items.update(props.entity.id, body)
    // Fotos en serie (SQLite admite un escritor a la vez).
    const ordered = [...photos.value].sort((a, b) => Number(b.primary) - Number(a.primary))
    for (const p of ordered) {
      await api.items.uploadAttachment(saved.id, p.file, { type: 'photo', primary: p.primary, name: `${saved.name}.jpg` })
    }
    photos.value = []
    if (saved.isLocation || props.entity.isLocation) void locations.refresh()
    notifySuccess(t('common.saved'))
    emit('saved')
    await navigateTo(entityPath(saved))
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
  <form class="space-y-5" @submit.prevent="save">
    <section v-if="!isLocation" class="liquid-glass-surface space-y-3 p-5" data-testid="edit-ai">
      <div class="flex flex-wrap gap-2" role="toolbar" :aria-label="t('entity.assistEdit')">
        <Button variant="glass" size="sm" type="button" @click="ai('picture-lookup')">
          <Camera aria-hidden="true" /> {{ t('ai.pictureTitle') }}
        </Button>
        <Button variant="glass" size="sm" type="button" @click="ai('ai-lookup')">
          <Sparkles aria-hidden="true" /> {{ t('ai.lookupTitle') }}
        </Button>
        <Button variant="glass" size="sm" type="button" data-testid="find-photos" @click="findPhotos">
          <ImageDown aria-hidden="true" /> {{ t('ai.imageSearch') }}
        </Button>
      </div>
      <p class="vibrancy text-xs" role="status">
        {{ aiApplied ? t('ai.editApplied') : t('ai.editHelp') }}
      </p>
      <div v-if="photos.length">
        <span class="mb-1.5 block px-1 text-sm font-medium">{{ t('ai.newPhotos') }}</span>
        <PhotoUploader v-model="photos" input-id="edit-ai-photos" />
      </div>
    </section>

    <section class="liquid-glass-surface grid gap-4 p-5 sm:grid-cols-2">
      <div v-if="isLocation" class="flex items-center gap-4 sm:col-span-2">
        <LocationIcon :icon="form.icon" :name="form.name" size="xl" />
        <Button variant="glass" type="button" @click="pickIcon">
          {{ t('location.chooseIcon') }}
        </Button>
      </div>
      <Field :label="t('common.name')" for="ed-name" class="sm:col-span-2">
        <Input id="ed-name" v-model="form.name" required maxlength="255" />
      </Field>
      <Field :label="t('entity.type')" for="ed-type" :hint="t('entity.typeHint')">
        <Select id="ed-type" v-model="form.entityTypeId" :options="typeOptions" />
      </Field>
      <Field :label="t('entity.assetId')" for="ed-asset">
        <Input id="ed-asset" v-model="form.assetId" maxlength="20" class="font-mono" placeholder="000-001" />
      </Field>
      <Field :label="isLocation ? t('location.parent') : t('entity.container')" for="ed-parent">
        <LocationSelect id="ed-parent" v-model="parent" :exclude="entity.id" clearable />
      </Field>
      <Field v-if="!isLocation" :label="t('entity.locationOverride')" for="ed-override" :hint="t('entity.locationOverrideHint')">
        <LocationSelect id="ed-override" v-model="override" :exclude="entity.id" clearable />
      </Field>
      <Field :label="t('nav.tags')" for="ed-tags" class="sm:col-span-2">
        <TagMultiSelect id="ed-tags" ref="tagSelect" v-model="tagIds" />
        <AiTagSuggestions :names="pendingTags" @accept="acceptTags" />
      </Field>
      <Field :label="t('common.description')" for="ed-desc" class="sm:col-span-2">
        <Textarea id="ed-desc" v-model="form.description" :rows="3" maxlength="1000" />
      </Field>
      <label class="flex items-center justify-between gap-3 text-sm font-medium">{{ t('entity.archived') }} <Switch v-model="form.archived" /></label>
      <label v-if="isLocation" class="flex items-center justify-between gap-3 text-sm font-medium">{{ t('location.syncChildren') }} <Switch v-model="form.syncChildEntityLocations" /></label>
    </section>

    <section v-if="!isLocation" class="liquid-glass-surface grid gap-4 p-5 sm:grid-cols-3">
      <h2 class="text-lg font-semibold sm:col-span-3">
        {{ t('entity.details') }}
      </h2>
      <Field :label="t('entity.quantity')" for="ed-qty">
        <Input id="ed-qty" v-model.number="form.quantity" type="number" min="0" />
      </Field>
      <Field :label="t('entity.manufacturer')" for="ed-mfr">
        <Input id="ed-mfr" v-model="form.manufacturer" maxlength="255" />
      </Field>
      <Field :label="t('entity.modelNumber')" for="ed-model">
        <Input id="ed-model" v-model="form.modelNumber" maxlength="255" />
      </Field>
      <Field :label="t('entity.serialNumber')" for="ed-serial">
        <Input id="ed-serial" v-model="form.serialNumber" maxlength="255" />
      </Field>
      <label class="flex items-center justify-between gap-3 self-end pb-3 text-sm font-medium">{{ t('entity.insured') }} <Switch v-model="form.insured" /></label>
    </section>

    <section v-if="!isLocation" class="liquid-glass-surface grid gap-4 p-5 sm:grid-cols-3">
      <h2 class="text-lg font-semibold sm:col-span-3">
        {{ t('entity.purchase') }}
      </h2>
      <Field :label="t('entity.purchaseFrom')" for="ed-from">
        <Input id="ed-from" v-model="form.purchaseFrom" maxlength="255" />
      </Field>
      <Field :label="t('entity.purchasePrice')" for="ed-price">
        <Input id="ed-price" v-model.number="form.purchasePrice" type="number" min="0" step="0.01" />
      </Field>
      <Field :label="t('entity.purchaseDate')" for="ed-pdate">
        <Input id="ed-pdate" v-model="form.purchaseDate" type="date" />
      </Field>
      <h2 class="pt-2 text-lg font-semibold sm:col-span-3">
        {{ t('entity.warranty') }}
      </h2>
      <label class="flex items-center justify-between gap-3 self-end pb-3 text-sm font-medium">{{ t('entity.lifetime') }} <Switch v-model="form.lifetimeWarranty" /></label>
      <Field :label="t('entity.warrantyExpires')" for="ed-wexp">
        <Input id="ed-wexp" v-model="form.warrantyExpires" type="date" :disabled="form.lifetimeWarranty" />
      </Field>
      <Field :label="t('entity.warrantyDetails')" for="ed-wdet">
        <Input id="ed-wdet" v-model="form.warrantyDetails" maxlength="1000" />
      </Field>
      <h2 class="pt-2 text-lg font-semibold sm:col-span-3">
        {{ t('entity.sold') }}
      </h2>
      <Field :label="t('entity.soldTo')" for="ed-soldto">
        <Input id="ed-soldto" v-model="form.soldTo" maxlength="255" />
      </Field>
      <Field :label="t('entity.soldPrice')" for="ed-soldprice">
        <Input id="ed-soldprice" v-model.number="form.soldPrice" type="number" min="0" step="0.01" />
      </Field>
      <Field :label="t('entity.soldDate')" for="ed-solddate">
        <Input id="ed-solddate" v-model="form.soldDate" type="date" />
      </Field>
      <Field :label="t('entity.soldNotes')" for="ed-soldnotes" class="sm:col-span-3">
        <Textarea id="ed-soldnotes" v-model="form.soldNotes" :rows="2" maxlength="1000" />
      </Field>
    </section>

    <section class="liquid-glass-surface space-y-3 p-5">
      <h2 class="text-lg font-semibold">
        {{ t('fields.title') }}
      </h2>
      <FieldsEditor v-model="form.fields" />
    </section>

    <section class="liquid-glass-surface space-y-3 p-5">
      <Field :label="t('entity.notes')" for="ed-notes">
        <Textarea id="ed-notes" v-model="form.notes" :rows="5" maxlength="10000" />
      </Field>
    </section>

    <div class="sticky bottom-24 z-20 flex justify-end md:bottom-6">
      <Button type="submit" size="lg" class="shadow-glass" :disabled="busy || !form.name.trim()" data-testid="save-entity">
        <Loader2 v-if="busy" class="animate-spin" aria-hidden="true" />
        <Save v-else aria-hidden="true" />
        {{ t('common.save') }}
      </Button>
    </div>
  </form>
</template>
