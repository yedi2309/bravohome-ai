<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { definePageMeta, navigateTo, useRoute } from '#imports'
import { useUserApi } from '../../adapters/composables/use-user-api'
import { validatePassword } from '../../domain/password'
import AuthCard from '../components/Auth/AuthCard.vue'
import PasswordInput from '../components/Auth/PasswordInput.vue'
import { Button } from '../components/ui/button'
import { Field } from '../components/ui/field'
import { errorMessage, notifySuccess } from '../lib/notify'

/** Nueva contraseña con el token de un solo uso del enlace (`?token=`). */
definePageMeta({ layout: 'empty' })
const { t } = useI18n()
const route = useRoute()
const api = useUserApi()
const token = computed(() => (typeof route.query.token === 'string' ? route.query.token : ''))
const password = ref('')
const confirm = ref('')
const busy = ref(false)
const error = ref<string | null>(null)
const invalid = computed(() => (password.value && !validatePassword(password.value).ok ? t('auth.passwordRules', { min: 12, max: 128 }) : null))
const mismatch = computed(() => (confirm.value && confirm.value !== password.value ? t('auth.mismatch') : null))

async function submit() {
  if (invalid.value || mismatch.value || !token.value) return
  busy.value = true
  error.value = null
  try {
    await api.user.resetPassword({ token: token.value, password: password.value })
    notifySuccess(t('auth.resetDone'))
    await navigateTo('/')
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
  <AuthCard :title="t('auth.resetTitle')">
    <p v-if="!token" class="text-sm text-destructive" role="alert">
      {{ t('auth.resetNoToken') }}
    </p>
    <form v-else class="space-y-4" @submit.prevent="submit">
      <Field :label="t('auth.newPassword')" for="rp-pass" :error="invalid">
        <PasswordInput id="rp-pass" v-model="password" autocomplete="new-password" meter />
      </Field>
      <Field :label="t('auth.confirmPassword')" for="rp-confirm" :error="mismatch">
        <PasswordInput id="rp-confirm" v-model="confirm" autocomplete="new-password" />
      </Field>
      <p v-if="error" class="text-sm text-destructive" role="alert">
        {{ error }}
      </p>
      <Button type="submit" class="w-full" :disabled="busy || !password || !!invalid || !!mismatch || confirm !== password">
        {{ t('auth.resetSubmit') }}
      </Button>
    </form>
    <NuxtLink to="/" class="block text-center text-sm text-primary hover:underline">
      {{ t('auth.backToLogin') }}
    </NuxtLink>
  </AuthCard>
</template>
