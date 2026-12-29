<script setup lang="ts">
import { KeyRound, LogOut, Plus, Trash2 } from 'lucide-vue-next'
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta, navigateTo } from '#imports'
import type { APIKeyResponse } from '../../adapters/api/types/data-contracts'
import { useSession } from '../../adapters/composables/use-session'
import { useUserApi } from '../../adapters/composables/use-user-api'
import { SUPPORTED_LOCALES } from '../../adapters/i18n/create-i18n'
import { usePreferences } from '../../application/composables/use-view-preferences-sync'
import { validatePassword } from '../../domain/password'
import { THEMES } from '../../domain/themes'
import PageHeader from '../components/App/PageHeader.vue'
import ThemeToggle from '../components/App/ThemeToggle.vue'
import PasswordInput from '../components/Auth/PasswordInput.vue'
import PrinterSettingsForm from '../components/Printer/SettingsForm.vue'
import AISettingsForm from '../components/Profile/AISettingsForm.vue'
import { Button } from '../components/ui/button'
import { Dialog } from '../components/ui/dialog'
import { Field } from '../components/ui/field'
import { Input } from '../components/ui/input'
import { Select } from '../components/ui/select'
import { Switch } from '../components/ui/switch'
import { openDialog, useDialog } from '../composables/use-dialogs'
import { useFormat } from '../lib/format'
import { notifyError, notifySuccess } from '../lib/notify'

/**
 * Perfil (sección 5.2): datos, contraseña, cerrar todas las sesiones,
 * duplicado por defecto, idioma y formato, API keys, impresora BLE, 31 temas
 * y eliminación de la cuenta.
 */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const api = useUserApi()
const session = useSession()
const prefs = usePreferences()
const { date, relative } = useFormat()

const profile = ref({ name: session.user.value?.name ?? '', email: session.user.value?.email ?? '' })
async function saveProfile() {
  try {
    await api.user.update({ ...profile.value, defaultGroupId: session.user.value?.defaultGroupId ?? null })
    await session.reloadUser()
    notifySuccess(t('common.saved'))
  }
  catch (err) {
    notifyError(t, err)
  }
}

const pw = ref({ current: '', next: '' })
const pwError = computed(() => (pw.value.next && !validatePassword(pw.value.next, profile.value).ok ? t('auth.passwordRules', { min: 12, max: 128 }) : null))
async function changePassword() {
  if (pwError.value) return
  try {
    await api.user.changePassword({ current: pw.value.current, new: pw.value.next })
    pw.value = { current: '', next: '' }
    notifySuccess(t('profile.passwordChanged'))
  }
  catch (err) {
    notifyError(t, err)
  }
}

async function logoutAll() {
  const ok = await openDialog('confirm', { title: t('profile.logoutAll'), message: t('profile.logoutAllHelp'), confirm: t('profile.logoutAll') })
  if (!ok) return
  await api.user.logoutAll().catch(() => undefined)
  session.forget()
  await navigateTo('/')
}

const keys = shallowRef<APIKeyResponse[]>([])
async function loadKeys() {
  keys.value = await api.user.apiKeys().catch(() => [])
}
onMounted(loadKeys)
const keyDlg = useDialog('create-api-key')
const keyName = ref('')
const keyExpires = ref('')
const newToken = ref<string | null>(null)
async function newKey() {
  keyName.value = ''
  keyExpires.value = ''
  newToken.value = null
  await openDialog('create-api-key')
  newToken.value = null
  await loadKeys()
}
async function createKey() {
  try {
    const k = await api.user.createApiKey({ name: keyName.value.trim(), expiresAt: keyExpires.value ? new Date(`${keyExpires.value}T23:59:59`).toISOString() : null })
    newToken.value = k.token
  }
  catch (err) {
    notifyError(t, err)
  }
}
async function revokeKey(k: APIKeyResponse) {
  const ok = await openDialog('confirm', { title: t('profile.revokeKey'), message: k.name, destructive: true, confirm: t('profile.revoke') })
  if (!ok) return
  await api.user.deleteApiKey(k.id).catch(err => notifyError(t, err))
  await loadKeys()
}
async function copyToken() {
  if (newToken.value) await navigator.clipboard.writeText(newToken.value).catch(() => undefined)
  notifySuccess(t('common.copied'))
}

const LANG_NAMES: Record<string, string> = { es: 'Español', en: 'English' }
const language = computed({ get: () => prefs.value.language ?? '', set: (v: string) => { prefs.value.language = v || null } })
const formatLocale = computed({ get: () => prefs.value.overrideFormatLocale ?? '', set: (v: string) => { prefs.value.overrideFormatLocale = v || null } })
const FORMAT_LOCALES = ['es-ES', 'en-US', 'en-GB', 'de-DE', 'fr-FR', 'it-IT', 'pt-PT', 'pt-BR', 'nl-NL', 'ja-JP']

async function deleteAccount() {
  const ok = await openDialog('confirm', {
    title: t('profile.deleteAccount'), message: t('profile.deleteAccountHelp'), destructive: true, confirm: t('profile.deleteAccount'),
    typeToConfirm: session.user.value?.email ?? 'DELETE',
  })
  if (!ok) return
  try {
    await api.user.deleteAccount()
    session.forget()
    await navigateTo('/')
  }
  catch (err) {
    notifyError(t, err)
  }
}
</script>

<template>
  <div class="mx-auto max-w-3xl space-y-5">
    <PageHeader :title="t('nav.profile')" :subtitle="session.user.value?.email" />

    <form class="liquid-glass-surface grid gap-4 p-5 sm:grid-cols-2" @submit.prevent="saveProfile">
      <h2 class="text-lg font-semibold sm:col-span-2">
        {{ t('profile.account') }}
      </h2>
      <Field :label="t('common.name')" for="pf-name">
        <Input id="pf-name" v-model="profile.name" required maxlength="255" autocomplete="name" />
      </Field>
      <Field :label="t('auth.email')" for="pf-email">
        <Input id="pf-email" v-model="profile.email" type="email" required autocomplete="email" />
      </Field>
      <div class="flex justify-end sm:col-span-2">
        <Button type="submit">
          {{ t('common.save') }}
        </Button>
      </div>
    </form>

    <form v-if="!session.user.value?.oidc" class="liquid-glass-surface grid gap-4 p-5 sm:grid-cols-2" @submit.prevent="changePassword">
      <h2 class="text-lg font-semibold sm:col-span-2">
        {{ t('profile.password') }}
      </h2>
      <Field :label="t('profile.currentPassword')" for="pf-cur">
        <PasswordInput id="pf-cur" v-model="pw.current" autocomplete="current-password" />
      </Field>
      <Field :label="t('auth.newPassword')" for="pf-new" :error="pwError">
        <PasswordInput id="pf-new" v-model="pw.next" autocomplete="new-password" meter />
      </Field>
      <div class="flex flex-wrap justify-between gap-2 sm:col-span-2">
        <Button variant="glass" type="button" @click="logoutAll">
          <LogOut aria-hidden="true" /> {{ t('profile.logoutAll') }}
        </Button>
        <Button type="submit" :disabled="!pw.current || !pw.next || !!pwError">
          {{ t('profile.changePassword') }}
        </Button>
      </div>
    </form>

    <section class="liquid-glass-surface space-y-4 p-5">
      <div class="flex items-center justify-between gap-3">
        <h2 class="text-lg font-semibold">
          {{ t('theme.gallery') }}
        </h2>
        <ThemeToggle />
      </div>
      <ul class="grid grid-cols-2 gap-2 sm:grid-cols-4" role="radiogroup" :aria-label="t('theme.gallery')">
        <li v-for="th in THEMES" :key="th.id">
          <button
            type="button"
            role="radio"
            :data-theme="th.id"
            :aria-checked="prefs.theme === th.id"
            class="glass-press flex w-full items-center gap-2 rounded-2xl border bg-background p-2.5 text-left text-foreground"
            :class="prefs.theme === th.id ? 'ring-2 ring-ring' : ''"
            @click="prefs.theme = th.id"
          >
            <span class="flex -space-x-1" aria-hidden="true">
              <span class="size-4 rounded-full bg-primary ring-1 ring-background" />
              <span class="size-4 rounded-full bg-secondary ring-1 ring-background" />
              <span class="size-4 rounded-full bg-accent ring-1 ring-background" />
            </span>
            <span class="truncate text-xs font-medium">{{ th.label }}</span>
          </button>
        </li>
      </ul>
    </section>

    <section class="liquid-glass-surface grid gap-4 p-5 sm:grid-cols-2">
      <h2 class="text-lg font-semibold sm:col-span-2">
        {{ t('profile.language') }}
      </h2>
      <Field :label="t('profile.uiLanguage')" for="pf-lang">
        <Select id="pf-lang" v-model="language" :options="[{ value: '', label: t('profile.browserDefault') }, ...SUPPORTED_LOCALES.map(l => ({ value: l, label: LANG_NAMES[l] ?? l }))]" />
      </Field>
      <Field :label="t('profile.formatLocale')" for="pf-fmt" :hint="t('profile.formatExample', { date: date(new Date().toISOString(), 'long') })">
        <Select id="pf-fmt" v-model="formatLocale" :options="[{ value: '', label: t('profile.sameAsLanguage') }, ...FORMAT_LOCALES.map(l => ({ value: l, label: l }))]" />
      </Field>
    </section>

    <section class="liquid-glass-surface space-y-3 p-5">
      <h2 class="text-lg font-semibold">
        {{ t('profile.duplicateDefaults') }}
      </h2>
      <label class="flex items-center justify-between text-sm">{{ t('duplicate.attachments') }} <Switch v-model="prefs.duplicate.copyAttachments" /></label>
      <label class="flex items-center justify-between text-sm">{{ t('duplicate.fields') }} <Switch v-model="prefs.duplicate.copyCustomFields" /></label>
      <label class="flex items-center justify-between text-sm">{{ t('duplicate.maintenance') }} <Switch v-model="prefs.duplicate.copyMaintenance" /></label>
      <Field :label="t('duplicate.prefix')" for="pf-prefix">
        <Input id="pf-prefix" v-model="prefs.duplicate.copyPrefix" maxlength="100" />
      </Field>
    </section>

    <section class="liquid-glass-surface space-y-3 p-5">
      <h2 class="text-lg font-semibold">
        {{ t('printer.title') }}
      </h2>
      <PrinterSettingsForm />
    </section>

    <AISettingsForm />

    <section class="liquid-glass-surface space-y-3 p-5">
      <div class="flex items-center justify-between">
        <h2 class="text-lg font-semibold">
          {{ t('profile.apiKeys') }}
        </h2>
        <Button variant="glass" size="sm" @click="newKey">
          <Plus aria-hidden="true" /> {{ t('profile.newKey') }}
        </Button>
      </div>
      <p class="vibrancy text-sm">
        {{ t('profile.apiKeysHelp') }}
      </p>
      <ul class="space-y-1.5">
        <li v-for="k in keys" :key="k.id" class="glass-thin flex items-center gap-3 rounded-2xl px-3 py-2">
          <KeyRound class="size-4 opacity-60" aria-hidden="true" />
          <span class="min-w-0 flex-1">
            <span class="block truncate text-sm font-medium">{{ k.name }}</span>
            <span class="vibrancy text-xs">{{ t('profile.keyMeta', { created: date(k.createdAt), used: k.lastUsedAt ? relative(k.lastUsedAt) : t('profile.never'), expires: k.expiresAt ? date(k.expiresAt) : t('profile.never') }) }}</span>
          </span>
          <Button variant="ghost" size="icon" class="text-destructive" :aria-label="t('profile.revoke')" @click="revokeKey(k)">
            <Trash2 aria-hidden="true" />
          </Button>
        </li>
        <li v-if="keys.length === 0" class="vibrancy text-sm">
          {{ t('profile.noKeys') }}
        </li>
      </ul>
    </section>

    <section class="liquid-glass-surface space-y-3 border-destructive/40 p-5">
      <h2 class="text-lg font-semibold text-destructive">
        {{ t('profile.dangerZone') }}
      </h2>
      <Button variant="destructive" @click="deleteAccount">
        <Trash2 aria-hidden="true" /> {{ t('profile.deleteAccount') }}
      </Button>
    </section>

    <Dialog v-model:open="keyDlg.open.value" :title="t('profile.newKey')" size="sm">
      <div v-if="newToken" class="space-y-3">
        <p class="text-sm">
          {{ t('profile.keyOnce') }}
        </p>
        <code class="glass-thin block break-all rounded-2xl p-3 font-mono text-xs" data-testid="api-key-token">{{ newToken }}</code>
        <Button class="w-full" @click="copyToken">
          {{ t('common.copy') }}
        </Button>
      </div>
      <form v-else id="key-form" class="space-y-4" @submit.prevent="createKey">
        <Field :label="t('common.name')" for="key-name">
          <Input id="key-name" v-model="keyName" required maxlength="100" />
        </Field>
        <Field :label="t('profile.expires')" for="key-exp" :hint="t('profile.expiresHint')">
          <Input id="key-exp" v-model="keyExpires" type="date" />
        </Field>
      </form>
      <template #footer>
        <Button variant="secondary" @click="keyDlg.close()">
          {{ newToken ? t('common.close') : t('common.cancel') }}
        </Button>
        <Button v-if="!newToken" type="submit" form="key-form" :disabled="!keyName.trim()">
          {{ t('common.create') }}
        </Button>
      </template>
    </Dialog>
  </div>
</template>
