<script setup lang="ts">
import { LogOut, Trash2 } from 'lucide-vue-next'
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta, navigateTo } from '#imports'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useCollections } from '../../../application/composables/use-collections'
import CurrencySelect from '../../components/App/CurrencySelect.vue'
import CollectionTabs from '../../components/Collection/Tabs.vue'
import { Button } from '../../components/ui/button'
import { Field } from '../../components/ui/field'
import { Input } from '../../components/ui/input'
import { openDialog } from '../../composables/use-dialogs'
import { notifyError, notifySuccess } from '../../lib/notify'

/** Nombre y moneda de la colección (solo propietario). */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const api = useUserApi()
const collections = useCollections()
const name = ref('')
const currency = ref('EUR')
watch(collections.active, (c) => {
  name.value = c?.name ?? ''
  currency.value = c?.currency ?? 'EUR'
}, { immediate: true })

async function save() {
  try {
    await api.group.update({ name: name.value.trim(), currency: currency.value })
    await collections.reload()
    notifySuccess(t('common.saved'))
  }
  catch (err) {
    notifyError(t, err)
  }
}

async function remove() {
  const c = collections.active.value
  if (!c) return
  const ok = await openDialog('confirm', { title: t('collection.delete'), message: t('collection.deleteHelp'), destructive: true, confirm: t('collection.delete'), typeToConfirm: c.name })
  if (!ok) return
  try {
    await api.group.delete()
    await collections.reload()
    await navigateTo('/home')
  }
  catch (err) {
    notifyError(t, err)
  }
}
</script>

<template>
  <div>
    <CollectionTabs :title="t('collection.tabs.settings')" />
    <p v-if="!collections.isOwner.value" class="vibrancy text-sm">
      {{ t('collection.ownerOnly') }}
    </p>
    <template v-else>
      <form class="liquid-glass-surface grid max-w-2xl gap-4 p-5 sm:grid-cols-2" @submit.prevent="save">
        <Field :label="t('common.name')" for="cs-name">
          <Input id="cs-name" v-model="name" required maxlength="255" />
        </Field>
        <Field :label="t('collection.currency')" for="cs-cur">
          <CurrencySelect id="cs-cur" v-model="currency" />
        </Field>
        <div class="flex justify-end sm:col-span-2">
          <Button type="submit" :disabled="!name.trim()">
            {{ t('common.save') }}
          </Button>
        </div>
      </form>
      <section class="liquid-glass-surface mt-5 max-w-2xl space-y-3 p-5">
        <h2 class="text-lg font-semibold text-destructive">
          {{ t('profile.dangerZone') }}
        </h2>
        <Button variant="destructive" @click="remove">
          <Trash2 aria-hidden="true" /> {{ t('collection.delete') }}
        </Button>
      </section>
    </template>
    <Button variant="ghost" class="mt-4" @click="openDialog('switch-collection')">
      <LogOut aria-hidden="true" /> {{ t('collection.switch') }}
    </Button>
  </div>
</template>
