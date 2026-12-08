<script setup lang="ts">
import { Boxes, MapPin, PiggyBank, ShieldCheck } from 'lucide-vue-next'
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta } from '#imports'
import { useUserApi } from '../../adapters/composables/use-user-api'
import type { APISummary } from '../../adapters/api/types/data-contracts'
import { usePreferences } from '../../application/composables/use-view-preferences-sync'
import { formatAssetId } from '../../domain/asset-id'
import { THEMES } from '../../domain/themes'
import StatCard from '../components/App/StatCard.vue'
import ThemeToggle from '../components/App/ThemeToggle.vue'
import { Badge } from '../components/ui/badge'
import { Button } from '../components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '../components/ui/card'
import { Input } from '../components/ui/input'
import { Label } from '../components/ui/label'

/**
 * Página provisional de la Fase 7: muestra el sistema de diseño (Liquid
 * Glass, 31 temas, i18n ICU) y el estado de la instancia. La Fase 8 la
 * sustituye por el login.
 */
definePageMeta({ layout: 'default' })

const { t, n } = useI18n()
const api = useUserApi()
const prefs = usePreferences()
const status = ref<APISummary | null>(null)
const offline = ref(false)
const query = ref('')

onMounted(async () => {
  try {
    status.value = await api.user.status()
  }
  catch {
    offline.value = true
  }
})

const money = (v: number) => n(v, { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 })
</script>

<template>
  <div class="space-y-8">
    <section class="space-y-2">
      <h1 class="text-4xl font-bold md:text-5xl">
        {{ t('preview.title') }}
      </h1>
      <p class="vibrancy text-lg">
        {{ t('preview.subtitle') }}
      </p>
    </section>

    <section :aria-label="t('preview.kpis')" class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
      <StatCard :label="t('inventory.itemsTitle')" :value="n(128)" :icon="Boxes" :hint="t('inventory.items', { count: 128 })" />
      <StatCard :label="t('inventory.locationsTitle')" :value="n(14)" :icon="MapPin" />
      <StatCard :label="t('inventory.value')" :value="money(18450)" :icon="PiggyBank" />
      <StatCard :label="t('inventory.warranty')" :value="n(23)" :icon="ShieldCheck" :hint="`#${formatAssetId(42)}`" />
    </section>

    <div class="grid gap-6 lg:grid-cols-2">
      <Card>
        <CardHeader>
          <CardTitle>{{ t('status.title') }}</CardTitle>
          <CardDescription v-if="status">
            {{ t('status.version', { version: status.build.version || 'dev' }) }}
          </CardDescription>
          <CardDescription v-else-if="offline">
            {{ t('status.offline') }}
          </CardDescription>
          <CardDescription v-else>
            {{ t('common.loading') }}
          </CardDescription>
        </CardHeader>
        <CardContent class="flex flex-wrap gap-2">
          <template v-if="status">
            <Badge>{{ status.title }}</Badge>
            <Badge variant="glass">
              {{ t('status.registration', { allowed: String(status.allowRegistration) }) }}
            </Badge>
            <Badge v-if="status.demo" variant="secondary">
              {{ t('status.demo') }}
            </Badge>
          </template>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{{ t('preview.buttons') }}</CardTitle>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="flex flex-wrap items-center gap-3">
            <Button>{{ t('common.save') }}</Button>
            <Button variant="glass">
              {{ t('common.search') }}
            </Button>
            <Button variant="secondary">
              {{ t('common.cancel') }}
            </Button>
            <Button variant="destructive">
              {{ t('common.delete') }}
            </Button>
            <ThemeToggle />
          </div>
          <div class="space-y-2">
            <Label for="preview-search">{{ t('preview.inputs') }}</Label>
            <Input id="preview-search" v-model="query" :placeholder="t('preview.placeholder')" />
          </div>
        </CardContent>
      </Card>
    </div>

    <Card>
      <CardHeader>
        <CardTitle>{{ t('theme.gallery') }}</CardTitle>
        <CardDescription>
          {{ t('theme.current', { name: THEMES.find(th => th.id === prefs.theme)?.label ?? prefs.theme }) }}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <ul class="grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-6">
          <li v-for="th in THEMES" :key="th.id">
            <button
              type="button"
              :data-theme="th.id"
              :aria-pressed="prefs.theme === th.id"
              class="glass-press flex w-full flex-col gap-2 rounded-2xl border bg-background p-3 text-left text-foreground"
              :class="prefs.theme === th.id ? 'ring-2 ring-ring' : ''"
              @click="prefs.theme = th.id"
            >
              <span class="flex gap-1" aria-hidden="true">
                <span class="size-4 rounded-full bg-primary" />
                <span class="size-4 rounded-full bg-secondary" />
                <span class="size-4 rounded-full bg-accent" />
              </span>
              <span class="truncate text-xs font-medium">{{ th.label }}</span>
            </button>
          </li>
        </ul>
      </CardContent>
    </Card>
  </div>
</template>
