<script setup lang="ts">
import { Loader2, LogIn, PlayCircle, ShieldCheck } from 'lucide-vue-next'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { definePageMeta, navigateTo, useRoute, useState } from '#imports'
import type { APISummary } from '../../adapters/api/types/data-contracts'
import { ApiError } from '../../adapters/api/http-client'
import { SessionCookieError, useSession } from '../../adapters/composables/use-session'
import { useUserApi } from '../../adapters/composables/use-user-api'
import { useCollections } from '../../application/composables/use-collections'
import { validateEmail, validatePassword } from '../../domain/password'
import AuthCard from '../components/Auth/AuthCard.vue'
import PasswordInput from '../components/Auth/PasswordInput.vue'
import { Button } from '../components/ui/button'
import { Checkbox } from '../components/ui/checkbox'
import { Field } from '../components/ui/field'
import { Input } from '../components/ui/input'
import { errorMessage, notifySuccess } from '../lib/notify'

/**
 * Inicio de sesión (sección 5.2): login local, registro, invitación
 * (`?token=`), OIDC con `autoRedirect` y `?oidc_error=`, y cuenta demo.
 */
definePageMeta({ layout: 'empty' })

const { t } = useI18n()
const route = useRoute()
const api = useUserApi()
const session = useSession()
const redirect = useState<string | null>('authRedirect', () => null)

const status = ref<APISummary | null>(null)
const mode = ref<'login' | 'register'>('login')
const email = ref('')
const name = ref('')
const password = ref('')
const remember = ref(true)
const busy = ref(false)
const error = ref<string | null>(null)
const invite = computed(() => (typeof route.query.token === 'string' ? route.query.token : null))
const oidcError = computed(() => (typeof route.query.oidc_error === 'string' ? route.query.oidc_error.slice(0, 80) : null))

const localAllowed = computed(() => status.value?.oidc.allowLocal !== false || !status.value?.oidc.enabled)
const canRegister = computed(() => localAllowed.value && (status.value?.allowRegistration || invite.value !== null))

onMounted(async () => {
  if (invite.value) mode.value = 'register'
  // Con sesión válida se entra directamente.
  if (session.hasSessionCookie()) {
    try {
      await session.ensureUser()
      return go()
    }
    catch {
      session.forget()
    }
  }
  try {
    status.value = await session.ensureStatus()
  }
  catch {
    error.value = t('status.offline')
    return
  }
  const s = status.value
  if (s.oidc.enabled && s.oidc.autoRedirect && !oidcError.value && !invite.value) oidc()
})

function go() {
  const to = redirect.value && redirect.value.startsWith('/') && !redirect.value.startsWith('//') ? redirect.value : '/home'
  redirect.value = null
  return navigateTo(invite.value ? { path: '/home', query: { token: invite.value } } : to)
}

function oidc() {
  window.location.assign(api.user.oidcLoginUrl())
}

const formError = computed(() => {
  if (mode.value === 'login') return null
  const e = validateEmail(email.value)
  if (email.value && !e.ok) return t('auth.invalidEmail')
  const p = validatePassword(password.value, { email: email.value, name: name.value })
  if (password.value && !p.ok) return t('auth.passwordRules', { min: 12, max: 128 })
  return null
})

async function submit() {
  error.value = null
  busy.value = true
  try {
    if (mode.value === 'register') {
      if (formError.value) return
      await api.user.register({ email: email.value.trim(), name: name.value.trim(), password: password.value, token: invite.value ?? undefined })
      notifySuccess(t('auth.registered'))
    }
    await session.login({ username: email.value.trim(), password: password.value, stayLoggedIn: remember.value })
    if (!invite.value) await useCollections().ensure(session.user.value?.defaultGroupId ?? null).catch(() => null)
    await go()
  }
  catch (err) {
    error.value = loginError(err)
  }
  finally {
    busy.value = false
  }
}

/**
 * Mensaje del formulario: un 401 del propio login son credenciales
 * incorrectas (no una sesión caducada), y un login aceptado cuya sesión no
 * llega a la siguiente petición es una cookie que el navegador no guardó.
 */
function loginError(err: unknown): string {
  if (err instanceof SessionCookieError) return t('auth.cookieRejected')
  if (err instanceof ApiError && (err.status === 401 || err.status === 403) && !err.fromBackend) return t('auth.proxyRejected')
  if (err instanceof ApiError && err.status === 401) return t('auth.invalidCredentials')
  return errorMessage(t, err)
}

function demo() {
  email.value = 'demo@example.com'
  password.value = 'demodemo'
  mode.value = 'login'
  void submit()
}
</script>

<template>
  <AuthCard :title="mode === 'login' ? t('auth.loginTitle') : t('auth.registerTitle')" :subtitle="invite ? t('auth.inviteSubtitle') : t('app.tagline')">
    <p v-if="oidcError" class="rounded-2xl bg-destructive/10 px-4 py-3 text-sm text-destructive" role="alert">
      {{ t('auth.oidcError', { reason: oidcError }) }}
    </p>

    <Button v-if="status?.oidc.enabled" variant="glass" size="lg" class="w-full" @click="oidc">
      <ShieldCheck aria-hidden="true" /> {{ status.oidc.buttonText || t('auth.oidc') }}
    </Button>

    <form v-if="localAllowed" class="space-y-4" novalidate @submit.prevent="submit">
      <Field v-if="mode === 'register'" :label="t('common.name')" for="auth-name">
        <Input id="auth-name" v-model="name" autocomplete="name" required maxlength="255" />
      </Field>
      <Field :label="t('auth.email')" for="auth-email">
        <Input id="auth-email" v-model="email" type="email" autocomplete="username" required maxlength="254" inputmode="email" />
      </Field>
      <Field :label="t('auth.password')" for="auth-password" :error="formError">
        <PasswordInput id="auth-password" v-model="password" :autocomplete="mode === 'login' ? 'current-password' : 'new-password'" :meter="mode === 'register'" />
      </Field>
      <div v-if="mode === 'login'" class="flex items-center justify-between gap-3 text-sm">
        <label class="flex items-center gap-2">
          <Checkbox v-model="remember" /> {{ t('auth.remember') }}
        </label>
        <NuxtLink to="/forgot-password" class="text-primary hover:underline">
          {{ t('auth.forgot') }}
        </NuxtLink>
      </div>
      <p v-if="error" class="text-sm text-destructive" role="alert" data-testid="auth-error">
        {{ error }}
      </p>
      <Button type="submit" size="lg" class="w-full" :disabled="busy || !email || !password || (mode === 'register' && !name)" data-testid="auth-submit">
        <Loader2 v-if="busy" class="animate-spin" aria-hidden="true" />
        <LogIn v-else aria-hidden="true" />
        {{ mode === 'login' ? t('auth.login') : t('auth.register') }}
      </Button>
    </form>

    <div class="flex flex-col items-center gap-2 text-sm">
      <button v-if="canRegister && mode === 'login'" type="button" class="text-primary hover:underline" @click="mode = 'register'">
        {{ t('auth.noAccount') }}
      </button>
      <button v-if="mode === 'register'" type="button" class="text-primary hover:underline" @click="mode = 'login'">
        {{ t('auth.haveAccount') }}
      </button>
      <Button v-if="status?.demo" variant="secondary" class="w-full" @click="demo">
        <PlayCircle aria-hidden="true" /> {{ t('auth.demo') }}
      </Button>
    </div>
  </AuthCard>
</template>
