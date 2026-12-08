<script setup lang="ts">
import { MailCheck } from 'lucide-vue-next'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { definePageMeta } from '#imports'
import { useUserApi } from '../../adapters/composables/use-user-api'
import AuthCard from '../components/Auth/AuthCard.vue'
import { Button } from '../components/ui/button'
import { Field } from '../components/ui/field'
import { Input } from '../components/ui/input'
import { errorMessage } from '../lib/notify'

/** Solicitud de restablecimiento. La respuesta es siempre la misma (sin enumeración de cuentas). */
definePageMeta({ layout: 'empty' })
const { t } = useI18n()
const api = useUserApi()
const email = ref('')
const sent = ref(false)
const busy = ref(false)
const error = ref<string | null>(null)

async function submit() {
  busy.value = true
  error.value = null
  try {
    await api.user.forgotPassword({ email: email.value.trim() })
    sent.value = true
  }
  catch (err) {
    error.value = errorMessage(t, err)
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <AuthCard :title="t('auth.forgotTitle')" :subtitle="t('auth.forgotHelp')">
    <div v-if="sent" class="flex flex-col items-center gap-3 text-center" role="status">
      <MailCheck class="size-10 text-primary" aria-hidden="true" />
      <p class="text-sm">
        {{ t('auth.forgotSent') }}
      </p>
    </div>
    <form v-else class="space-y-4" @submit.prevent="submit">
      <Field :label="t('auth.email')" for="fp-email">
        <Input id="fp-email" v-model="email" type="email" autocomplete="username" required />
      </Field>
      <p v-if="error" class="text-sm text-destructive" role="alert">
        {{ error }}
      </p>
      <Button type="submit" class="w-full" :disabled="busy || !email">
        {{ t('auth.sendLink') }}
      </Button>
    </form>
    <NuxtLink to="/" class="block text-center text-sm text-primary hover:underline">
      {{ t('auth.backToLogin') }}
    </NuxtLink>
  </AuthCard>
</template>
