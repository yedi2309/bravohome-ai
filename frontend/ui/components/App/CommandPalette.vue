<script setup lang="ts">
import fuzzysort from 'fuzzysort'
import { Box, MapPin, Package, ScanLine, Search, Tag } from 'lucide-vue-next'
import { computed, nextTick, ref, shallowRef, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { navigateTo } from '#imports'
import type { EntitySummaryResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useCollections } from '../../../application/composables/use-collections'
import { entityPath } from '../../../domain/scan'
import { openDialog, useDialog, useDialogHotkey } from '../../composables/use-dialogs'
import { Dialog } from '../ui/dialog'
import { NAV } from './nav'

/**
 * Command Palette (sección 5.3): Ctrl+` la abre; dentro, 1/2/3 crean
 * artículo, ubicación o etiqueta, y fuera de un campo Shift+1/2/3 lo hacen
 * directamente. Busca páginas (fuzzysort) y entidades (API).
 */
const { t } = useI18n()
const api = useUserApi()
const { isOwner } = useCollections()
const { open, close } = useDialog('command-palette')
const query = ref('')
const selected = ref(0)
const entities = shallowRef<EntitySummaryResponse[]>([])
const input = ref<HTMLInputElement | null>(null)

interface Entry { id: string, label: string, hint?: string, icon: Component, run: () => void }

const create = (id: 'create-item' | 'create-location' | 'create-tag') => () => {
  close()
  void openDialog(id)
}

const actions = computed<Entry[]>(() => [
  { id: 'a1', label: t('actions.createItem'), hint: '1', icon: Package, run: create('create-item') },
  { id: 'a2', label: t('actions.createLocation'), hint: '2', icon: MapPin, run: create('create-location') },
  { id: 'a3', label: t('actions.createTag'), hint: '3', icon: Tag, run: create('create-tag') },
  { id: 'a4', label: t('scanner.open'), icon: ScanLine, run: () => { close(); void openDialog('scanner') } },
])

const pages = computed<Entry[]>(() => NAV.filter(n => !n.ownerOnly || isOwner.value).map(n => ({
  id: n.to, label: t(n.label), icon: n.icon, run: () => { close(); void navigateTo(n.to) },
})))

const results = computed<Entry[]>(() => {
  const q = query.value.trim()
  const base = [...actions.value, ...pages.value]
  const matched = q === '' ? base : fuzzysort.go(q, base, { key: 'label', limit: 8 }).map(r => r.obj)
  const ents = entities.value.map<Entry>(e => ({
    id: e.id, label: e.name, hint: e.assetId || undefined, icon: e.isLocation ? MapPin : Box,
    run: () => { close(); void navigateTo(entityPath(e)) },
  }))
  const searchAll: Entry[] = q === '' ? [] : [{
    id: 'search', label: t('palette.searchFor', { q }), icon: Search,
    run: () => { close(); void navigateTo({ path: '/search', query: { q } }) },
  }]
  return [...matched, ...ents, ...searchAll]
})

let timer: ReturnType<typeof setTimeout> | null = null
let ctrl: AbortController | null = null
watch(query, (q) => {
  selected.value = 0
  if (timer) clearTimeout(timer)
  ctrl?.abort()
  if (q.trim().length < 2) {
    entities.value = []
    return
  }
  timer = setTimeout(async () => {
    ctrl = new AbortController()
    try {
      entities.value = (await api.items.list({ q: q.trim(), pageSize: 6, includeArchived: false }, ctrl.signal)).items
    }
    catch {
      entities.value = []
    }
  }, 200)
})

watch(open, async (v) => {
  if (!v) return
  query.value = ''
  entities.value = []
  await nextTick()
  input.value?.focus()
})

function onKey(e: KeyboardEvent) {
  const n = results.value.length
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    selected.value = (selected.value + 1) % Math.max(n, 1)
  }
  else if (e.key === 'ArrowUp') {
    e.preventDefault()
    selected.value = (selected.value - 1 + n) % Math.max(n, 1)
  }
  else if (e.key === 'Enter') {
    e.preventDefault()
    results.value[selected.value]?.run()
  }
  else if (query.value === '' && ['1', '2', '3'].includes(e.key)) {
    e.preventDefault()
    actions.value[Number(e.key) - 1]!.run()
  }
}

useDialogHotkey([
  [{ key: '`', ctrl: true }, () => (open.value ? close() : void openDialog('command-palette'))],
  [{ key: '1', shift: true }, () => void openDialog('create-item')],
  [{ key: '2', shift: true }, () => void openDialog('create-location')],
  [{ key: '3', shift: true }, () => void openDialog('create-tag')],
])
</script>

<template>
  <Dialog v-model:open="open" :title="t('palette.title')" hide-title size="md" class="md:top-[20%] md:translate-y-0">
    <div class="space-y-3">
      <div class="relative">
        <Search class="pointer-events-none absolute left-4 top-1/2 size-4 -translate-y-1/2 opacity-60" aria-hidden="true" />
        <input
          ref="input"
          v-model="query"
          type="text"
          role="combobox"
          aria-expanded="true"
          aria-controls="palette-results"
          :aria-activedescendant="results[selected] ? `palette-${selected}` : undefined"
          :placeholder="t('palette.placeholder')"
          class="glass-thin h-12 w-full rounded-full pl-11 pr-4 text-base focus-visible:ring-2 focus-visible:ring-ring"
          @keydown="onKey"
        >
      </div>
      <ul id="palette-results" role="listbox" class="max-h-[50dvh] space-y-0.5 overflow-y-auto">
        <li
          v-for="(r, i) in results"
          :id="`palette-${i}`"
          :key="r.id"
          role="option"
          :aria-selected="i === selected"
          class="flex cursor-pointer items-center gap-3 rounded-2xl px-3 py-2.5 text-sm"
          :class="i === selected ? 'glass-selected' : 'hover:bg-foreground/5'"
          @mouseenter="selected = i"
          @click="r.run()"
        >
          <component :is="r.icon" class="size-4 shrink-0 opacity-70" aria-hidden="true" />
          <span class="min-w-0 flex-1 truncate">{{ r.label }}</span>
          <kbd v-if="r.hint" class="vibrancy text-xs">{{ r.hint }}</kbd>
        </li>
        <li v-if="results.length === 0" class="vibrancy px-3 py-6 text-center text-sm">
          {{ t('common.noResults') }}
        </li>
      </ul>
      <p class="vibrancy text-center text-xs">
        {{ t('palette.help') }}
      </p>
    </div>
  </Dialog>
</template>
