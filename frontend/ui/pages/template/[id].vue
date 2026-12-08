<script setup lang="ts">
import { PackagePlus, Save, Trash2 } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta, navigateTo, useRoute } from '#imports'
import type { TemplateRequest } from '../../../adapters/api/types/data-contracts'
import { toFieldRequest } from '../../../adapters/api/mappers'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import EmptyState from '../../components/App/EmptyState.vue'
import PageHeader from '../../components/App/PageHeader.vue'
import FieldsEditor from '../../components/Entity/FieldsEditor.vue'
import LocationSelect from '../../components/Location/Select.vue'
import TagMultiSelect from '../../components/Tag/MultiSelect.vue'
import { Button } from '../../components/ui/button'
import { Field } from '../../components/ui/field'
import { Input } from '../../components/ui/input'
import { Switch } from '../../components/ui/switch'
import { Textarea } from '../../components/ui/textarea'
import { openDialog } from '../../composables/use-dialogs'
import { errorMessage, notifyError, notifySuccess } from '../../lib/notify'

definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const route = useRoute()
const api = useUserApi()
const id = computed(() => String(route.params.id))
const form = ref<TemplateRequest | null>(null)
const error = ref<unknown>(null)
const busy = ref(false)

watch(id, async (v) => {
  try {
    const tp = await api.templates.get(v)
    form.value = { ...tp, fields: tp.fields.map(toFieldRequest) }
  }
  catch (err) {
    error.value = err
  }
}, { immediate: true })

const loc = computed({ get: () => form.value?.defaultLocationId ?? null, set: (v: string | null) => { form.value!.defaultLocationId = v } })
const tagIds = computed({ get: () => form.value?.defaultTagIds ?? [], set: (v: string[]) => { form.value!.defaultTagIds = v } })

async function save() {
  if (!form.value?.name.trim()) return
  busy.value = true
  try {
    await api.templates.update(id.value, { ...form.value, fields: (form.value.fields ?? []).filter(f => f.name.trim()) })
    notifySuccess(t('common.saved'))
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}

async function remove() {
  const ok = await openDialog('confirm', { title: t('template.deleteTitle'), message: form.value?.name ?? '', destructive: true, confirm: t('common.delete') })
  if (!ok) return
  try {
    await api.templates.delete(id.value)
    await navigateTo('/templates')
  }
  catch (err) {
    notifyError(t, err)
  }
}
</script>

<template>
  <div class="mx-auto max-w-3xl">
    <EmptyState v-if="error" :title="t('entity.notFound')" :text="errorMessage(t, error)" />
    <form v-else-if="form" class="space-y-5" @submit.prevent="save">
      <PageHeader :title="form.name || t('template.untitled')">
        <Button variant="glass" type="button" @click="openDialog('create-item', { templateId: id })">
          <PackagePlus aria-hidden="true" /> {{ t('template.useIt') }}
        </Button>
        <Button variant="ghost" type="button" class="text-destructive" @click="remove">
          <Trash2 aria-hidden="true" /> {{ t('common.delete') }}
        </Button>
      </PageHeader>
      <section class="liquid-glass-surface grid gap-4 p-5 sm:grid-cols-2">
        <Field :label="t('template.name')" for="tp-name">
          <Input id="tp-name" v-model="form.name" required maxlength="255" />
        </Field>
        <Field :label="t('common.description')" for="tp-desc">
          <Input id="tp-desc" v-model="form.description" maxlength="1000" />
        </Field>
      </section>
      <section class="liquid-glass-surface grid gap-4 p-5 sm:grid-cols-2">
        <h2 class="text-lg font-semibold sm:col-span-2">
          {{ t('template.defaults') }}
        </h2>
        <Field :label="t('common.name')" for="tp-dname">
          <Input id="tp-dname" v-model="form.defaultName" maxlength="255" />
        </Field>
        <Field :label="t('entity.quantity')" for="tp-qty">
          <Input id="tp-qty" v-model.number="form.defaultQuantity" type="number" min="0" />
        </Field>
        <Field :label="t('entity.manufacturer')" for="tp-mfr">
          <Input id="tp-mfr" v-model="form.defaultManufacturer" maxlength="255" />
        </Field>
        <Field :label="t('entity.modelNumber')" for="tp-model">
          <Input id="tp-model" v-model="form.defaultModelNumber" maxlength="255" />
        </Field>
        <Field :label="t('entity.location')" for="tp-loc">
          <LocationSelect id="tp-loc" v-model="loc" clearable />
        </Field>
        <Field :label="t('nav.tags')" for="tp-tags">
          <TagMultiSelect id="tp-tags" v-model="tagIds" />
        </Field>
        <Field :label="t('common.description')" for="tp-ddesc" class="sm:col-span-2">
          <Textarea id="tp-ddesc" v-model="form.defaultDescription" :rows="2" maxlength="1000" />
        </Field>
        <label class="flex items-center justify-between text-sm font-medium">{{ t('entity.insured') }} <Switch v-model="form.defaultInsured" /></label>
        <label class="flex items-center justify-between text-sm font-medium">{{ t('entity.lifetime') }} <Switch v-model="form.defaultLifetimeWarranty" /></label>
        <label class="flex items-center justify-between text-sm font-medium">{{ t('template.includePurchase') }} <Switch v-model="form.includePurchaseFields" /></label>
        <label class="flex items-center justify-between text-sm font-medium">{{ t('template.includeWarranty') }} <Switch v-model="form.includeWarrantyFields" /></label>
        <label class="flex items-center justify-between text-sm font-medium">{{ t('template.includeSold') }} <Switch v-model="form.includeSoldFields" /></label>
      </section>
      <section class="liquid-glass-surface space-y-3 p-5">
        <h2 class="text-lg font-semibold">
          {{ t('fields.title') }}
        </h2>
        <FieldsEditor v-model="form.fields" />
      </section>
      <div class="flex justify-end">
        <Button type="submit" size="lg" :disabled="busy || !form.name.trim()">
          <Save aria-hidden="true" /> {{ t('common.save') }}
        </Button>
      </div>
    </form>
  </div>
</template>
