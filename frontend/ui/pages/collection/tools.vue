<script setup lang="ts">
import { AlertTriangle, Archive, Download, FileDown, FileUp, Loader2, Play, Trash2, Upload } from 'lucide-vue-next'
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { definePageMeta } from '#imports'
import type { ExportResponse } from '../../../adapters/api/types/data-contracts'
import { useSession } from '../../../adapters/composables/use-session'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useCollections } from '../../../application/composables/use-collections'
import CollectionTabs from '../../components/Collection/Tabs.vue'
import { Button } from '../../components/ui/button'
import { Switch } from '../../components/ui/switch'
import { openDialog } from '../../composables/use-dialogs'
import { useLiveReload } from '../../composables/use-live-reload'
import { useFormat } from '../../lib/format'
import { downloadBlob, notifyError, notifySuccess } from '../../lib/notify'

/**
 * Herramientas de la colección (sección 5.2): reportes, CSV, backups ZIP con
 * progreso por WebSocket, acciones de mantenimiento y Danger Zone
 * (Wipe Inventory, solo propietario).
 */
definePageMeta({ middleware: 'auth' })
const { t } = useI18n()
const api = useUserApi()
const { isOwner, active } = useCollections()
const { status } = useSession()
const { date } = useFormat()
const busy = ref<string | null>(null)

async function task(key: string, fn: () => Promise<unknown>) {
  busy.value = key
  try {
    await fn()
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = null
  }
}

// --- Reportes y CSV --------------------------------------------------------
const bom = () => task('bom', async () => downloadBlob(await api.reports.billOfMaterials(), 'bill-of-materials.csv'))
const exportCsv = () => task('csv-out', async () => downloadBlob(await api.items.exportCsv(), 'bravohome-inventory.csv'))
async function importCsv(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  ;(e.target as HTMLInputElement).value = ''
  if (!file) return
  await task('csv-in', async () => {
    const r = await api.items.importCsv(file)
    notifySuccess(t('tools.csvImported', { created: r.created, updated: r.updated }))
  })
}

// --- Backups ZIP -----------------------------------------------------------
const exports = shallowRef<ExportResponse[]>([])
async function loadExports() {
  exports.value = await api.backups.list().catch(() => [])
}
useLiveReload(['export.mutation', 'import.mutation'], loadExports, 150)
const running = computed(() => exports.value.some(x => x.status === 'pending' || x.status === 'running'))

const createBackup = () => task('backup', async () => {
  await api.backups.create()
  await loadExports()
})
async function restore(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  ;(e.target as HTMLInputElement).value = ''
  if (!file) return
  const ok = await openDialog('confirm', { title: t('tools.restoreTitle'), message: t('tools.restoreHelp', { name: active.value?.name ?? '' }), destructive: true, confirm: t('tools.restore') })
  if (!ok) return
  await task('restore', async () => {
    await api.backups.restore(file)
    await loadExports()
  })
}
async function deleteExport(x: ExportResponse) {
  await task(`del-${x.id}`, async () => {
    await api.backups.delete(x.id)
    await loadExports()
  })
}
const STATUSES = ['pending', 'running', 'completed', 'failed'] as const
const statusKey = (s: string) => STATUSES.find(x => x === s) ?? 'pending'
const size = (b: number) => (b > 1 << 20 ? `${(b / (1 << 20)).toFixed(1)} MB` : `${Math.ceil(b / 1024)} KB`)

// --- Acciones --------------------------------------------------------------
const ACTIONS = [
  { key: 'ensureAssetIds', run: () => api.actions.ensureAssetIds() },
  { key: 'ensureImportRefs', run: () => api.actions.ensureImportRefs() },
  { key: 'setPrimaryPhotos', run: () => api.actions.setPrimaryPhotos() },
  { key: 'createMissingThumbnails', run: () => api.actions.createMissingThumbnails() },
  { key: 'zeroItemTimeFields', run: () => api.actions.zeroItemTimeFields() },
] as const
async function runAction(a: (typeof ACTIONS)[number]) {
  const ok = await openDialog('confirm', { title: t(`tools.actions.${a.key}.title`), message: t(`tools.actions.${a.key}.help`), confirm: t('tools.run') })
  if (!ok) return
  await task(a.key, async () => {
    const r = await a.run()
    notifySuccess(t('tools.actionDone', { count: r.completed }))
  })
}

// --- Danger Zone -----------------------------------------------------------
const wipe = ref({ wipeTags: false, wipeLocations: false, wipeMaintenance: false })
async function wipeInventory() {
  const ok = await openDialog('confirm', {
    title: t('tools.wipeTitle'), message: t('tools.wipeHelp'), destructive: true, confirm: t('tools.wipe'), typeToConfirm: active.value?.name ?? 'WIPE',
  })
  if (!ok) return
  await task('wipe', async () => {
    const r = await api.actions.wipeInventory(wipe.value)
    notifySuccess(t('tools.wiped', { count: r.completed }))
  })
}
</script>

<template>
  <div class="space-y-5">
    <CollectionTabs :title="t('collection.tabs.tools')" />

    <section class="liquid-glass-surface space-y-3 p-5">
      <h2 class="text-lg font-semibold">
        {{ t('tools.reports') }}
      </h2>
      <div class="flex flex-wrap gap-2">
        <Button variant="glass" :disabled="busy === 'bom'" @click="bom">
          <FileDown aria-hidden="true" /> {{ t('tools.bom') }}
        </Button>
      </div>
    </section>

    <section class="liquid-glass-surface space-y-3 p-5">
      <h2 class="text-lg font-semibold">
        CSV
      </h2>
      <p class="vibrancy text-sm">
        {{ t('tools.csvHelp') }}
      </p>
      <div class="flex flex-wrap gap-2">
        <Button variant="glass" :disabled="busy === 'csv-out'" @click="exportCsv">
          <Download aria-hidden="true" /> {{ t('common.export') }}
        </Button>
        <label class="glass liquid-glass-pill inline-flex h-10 cursor-pointer items-center gap-2 px-5 text-sm font-medium" :class="busy === 'csv-in' ? 'pointer-events-none opacity-50' : ''">
          <FileUp class="size-4" aria-hidden="true" /> {{ t('common.import') }}
          <input type="file" accept=".csv,text/csv" class="sr-only" @change="importCsv">
        </label>
      </div>
    </section>

    <section class="liquid-glass-surface space-y-3 p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-lg font-semibold">
          {{ t('tools.backups') }}
        </h2>
        <div class="flex flex-wrap gap-2">
          <Button :disabled="busy === 'backup' || running" @click="createBackup">
            <Archive aria-hidden="true" /> {{ t('tools.createBackup') }}
          </Button>
          <label v-if="isOwner" class="glass liquid-glass-pill inline-flex h-10 cursor-pointer items-center gap-2 px-5 text-sm font-medium" :class="busy === 'restore' || running ? 'pointer-events-none opacity-50' : ''">
            <Upload class="size-4" aria-hidden="true" /> {{ t('tools.restore') }}
            <input type="file" accept=".zip,application/zip" class="sr-only" @change="restore">
          </label>
        </div>
      </div>
      <ul class="space-y-1.5" aria-live="polite">
        <li v-for="x in exports" :key="x.id" class="glass-thin flex flex-wrap items-center gap-3 rounded-2xl px-3 py-2 text-sm">
          <Loader2 v-if="x.status === 'pending' || x.status === 'running'" class="size-4 animate-spin" aria-hidden="true" />
          <span class="min-w-0 flex-1">
            <span class="font-medium">{{ t(`tools.kind.${x.kind === 'import' ? 'import' : 'export'}`) }}</span>
            <span class="vibrancy"> · {{ date(x.createdAt) }} · {{ t(`tools.status.${statusKey(x.status)}`) }}</span>
            <span v-if="x.sizeBytes" class="vibrancy"> · {{ size(x.sizeBytes) }}</span>
            <span v-if="x.error" class="block text-xs text-destructive">{{ x.error }}</span>
          </span>
          <div v-if="x.status === 'running' || x.status === 'pending'" class="h-1.5 w-32 overflow-hidden rounded-full bg-foreground/10" role="progressbar" :aria-valuenow="x.progress" aria-valuemin="0" aria-valuemax="100">
            <div class="h-full rounded-full bg-primary transition-[width] duration-spring" :style="{ width: `${Math.max(3, x.progress)}%` }" />
          </div>
          <Button v-if="x.status === 'completed' && x.kind !== 'import'" variant="ghost" size="icon" as="a" :href="api.backups.downloadUrl(x.id)" :aria-label="t('common.download')">
            <Download aria-hidden="true" />
          </Button>
          <Button variant="ghost" size="icon" class="text-destructive" :aria-label="t('common.delete')" @click="deleteExport(x)">
            <Trash2 aria-hidden="true" />
          </Button>
        </li>
        <li v-if="exports.length === 0" class="vibrancy text-sm">
          {{ t('tools.noBackups') }}
        </li>
      </ul>
    </section>

    <section class="liquid-glass-surface space-y-3 p-5">
      <h2 class="text-lg font-semibold">
        {{ t('tools.maintenanceActions') }}
      </h2>
      <ul class="grid gap-2 sm:grid-cols-2">
        <li v-for="a in ACTIONS" :key="a.key" class="glass-thin flex items-center gap-3 rounded-2xl p-3">
          <span class="min-w-0 flex-1">
            <span class="block text-sm font-medium">{{ t(`tools.actions.${a.key}.title`) }}</span>
            <span class="vibrancy block text-xs">{{ t(`tools.actions.${a.key}.help`) }}</span>
          </span>
          <Button variant="glass" size="sm" :disabled="busy === a.key" @click="runAction(a)">
            <Play aria-hidden="true" /> {{ t('tools.run') }}
          </Button>
        </li>
      </ul>
    </section>

    <section v-if="isOwner" class="liquid-glass-surface space-y-4 border-destructive/40 p-5" data-testid="danger-zone">
      <h2 class="flex items-center gap-2 text-lg font-semibold text-destructive">
        <AlertTriangle class="size-5" aria-hidden="true" /> {{ t('profile.dangerZone') }}
      </h2>
      <p class="text-sm">
        {{ t('tools.wipeHelp') }}
      </p>
      <div class="grid gap-2 sm:grid-cols-3">
        <label class="flex items-center justify-between gap-2 text-sm">{{ t('tools.wipeTags') }} <Switch v-model="wipe.wipeTags" /></label>
        <label class="flex items-center justify-between gap-2 text-sm">{{ t('tools.wipeLocations') }} <Switch v-model="wipe.wipeLocations" /></label>
        <label class="flex items-center justify-between gap-2 text-sm">{{ t('tools.wipeMaintenance') }} <Switch v-model="wipe.wipeMaintenance" /></label>
      </div>
      <p v-if="status?.demo" class="glass-thin rounded-2xl px-4 py-2 text-sm" role="note">
        {{ t('tools.wipeDemo') }}
      </p>
      <Button variant="destructive" :disabled="busy === 'wipe' || status?.demo" data-testid="wipe-inventory" @click="wipeInventory">
        <Trash2 aria-hidden="true" /> {{ t('tools.wipe') }}
      </Button>
    </section>
  </div>
</template>
