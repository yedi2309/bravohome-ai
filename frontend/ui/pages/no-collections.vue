<script setup lang="ts">
import { FolderPlus, LogOut } from 'lucide-vue-next'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta, navigateTo } from '#imports'
import { useSession } from '../../adapters/composables/use-session'
import { useUserApi } from '../../adapters/composables/use-user-api'
import { useCollections } from '../../application/composables/use-collections'
import AuthCard from '../components/Auth/AuthCard.vue'
import CurrencySelect from '../components/App/CurrencySelect.vue'
import { Button } from '../components/ui/button'
import { Field } from '../components/ui/field'
import { Input } from '../components/ui/input'
import { notifyError } from '../lib/notify'

/** El usuario no pertenece a ninguna colección: crear una o esperar una invitación. */
definePageMeta({ layout: 'empty', middleware: 'auth' })
const { t } = useI18n()
const api = useUserApi()
const session = useSession()
const collections = useCollections()
const name = ref('')
const currency = ref('EUR')
const busy = ref(false)

async function create() {
  busy.value = true
  try {
    const g = await api.group.create({ name: name.value.trim(), currency: currency.value })
    await collections.reload()
    collections.select(g.id)
    await navigateTo('/home')
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}

async function logout() {
  await session.logout()
  await navigateTo('/')
}
</script>

<template>
  <AuthCard :title="t('collection.noneTitle')" :subtitle="t('collection.noneHelp')">
    <form class="space-y-4" @submit.prevent="create">
      <Field :label="t('common.name')" for="nc-name">
        <Input id="nc-name" v-model="name" required maxlength="255" />
      </Field>
      <Field :label="t('collection.currency')" for="nc-currency">
        <CurrencySelect id="nc-currency" v-model="currency" />
      </Field>
      <Button type="submit" class="w-full" :disabled="busy || !name.trim()">
        <FolderPlus aria-hidden="true" /> {{ t('collection.create') }}
      </Button>
    </form>
    <Button variant="ghost" class="w-full" @click="logout">
      <LogOut aria-hidden="true" /> {{ t('auth.logout') }}
    </Button>
  </AuthCard>
</template>
