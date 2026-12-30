<script setup lang="ts">
import { Loader2, Sparkles, Upload } from 'lucide-vue-next'
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { iconifyPreviews, searchIconify } from '../../../adapters/api/iconify'
import { readAsDataUrl } from '../../../adapters/browser/images'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { matchLocationIcon, searchCatalog } from '../../../domain/location-icons'
import { useDialog } from '../../composables/use-dialogs'
import { notifyError } from '../../lib/notify'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import LocationIcon from './Icon.vue'
import { MDI_ICONS } from './icon-map'

/**
 * Selector de icono de ubicación (`Location/IconPicker.vue`, sección
 * 5.4.5): catálogo local con auto-sugerencia por nombre, búsqueda en vivo en
 * Iconify (solo colecciones monocromas) y subida directa. Los iconos de
 * Iconify y los subidos los descarga/sanea el backend y quedan como
 * `custom:<sha256>.<ext>`.
 */
const { t } = useI18n()
const api = useUserApi()
const { open, params, close } = useDialog('location-icon-picker')
const q = ref('')
/** Resultados de Iconify con su vista previa (data URL SVG). */
const remote = shallowRef<{ icon: string, src: string }[]>([])
const searching = ref(false)
const busy = ref(false)
let ctrl: AbortController | null = null
let timer: ReturnType<typeof setTimeout> | null = null

watch(open, (v) => {
  if (v) {
    q.value = ''
    remote.value = []
  }
})
const suggested = computed(() => matchLocationIcon(params.value?.name ?? ''))
const catalog = computed(() => searchCatalog(q.value).filter(d => MDI_ICONS[d.icon]))

watch(q, (v) => {
  if (timer) clearTimeout(timer)
  ctrl?.abort()
  if (v.trim().length < 2) {
    remote.value = []
    return
  }
  timer = setTimeout(async () => {
    ctrl = new AbortController()
    searching.value = true
    try {
      const icons = await searchIconify(v, ctrl.signal)
      const src = await iconifyPreviews(icons, ctrl.signal)
      remote.value = icons.filter(icon => src[icon]).map(icon => ({ icon, src: src[icon]! }))
    }
    catch {
      remote.value = []
    }
    finally {
      searching.value = false
    }
  }, 350)
})

async function useIconify(icon: string) {
  if (MDI_ICONS[icon]) return close({ icon })
  busy.value = true
  try {
    const r = await api.locationIcons.create({ iconify: icon })
    close({ icon: r.icon })
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}

async function upload(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  ;(e.target as HTMLInputElement).value = ''
  if (!file) return
  if (file.size > 512 * 1024) {
    notifyError(t, new Error(t('errors.tooLarge')))
    return
  }
  busy.value = true
  try {
    const r = await api.locationIcons.create({ data: await readAsDataUrl(file) })
    close({ icon: r.icon })
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="open" :title="t('location.chooseIcon')" :description="params?.name" size="lg">
    <div class="space-y-4">
      <div class="flex flex-wrap items-center gap-2">
        <input
          v-model="q"
          type="search"
          :placeholder="t('location.searchIcons')"
          :aria-label="t('location.searchIcons')"
          class="glass-thin h-11 min-w-0 flex-1 rounded-full px-4 text-sm focus-visible:ring-2 focus-visible:ring-ring"
        >
        <label class="glass liquid-glass-pill inline-flex h-11 cursor-pointer items-center gap-2 px-4 text-sm font-medium">
          <Upload class="size-4" aria-hidden="true" /> {{ t('location.uploadIcon') }}
          <input type="file" accept="image/svg+xml,image/png,image/jpeg,image/webp,image/gif" class="sr-only" @change="upload">
        </label>
        <Button variant="ghost" @click="close({ icon: '' })">
          {{ t('location.autoIcon') }}
        </Button>
      </div>

      <div v-if="suggested && !q" class="flex items-center gap-3">
        <Sparkles class="size-4 text-primary" aria-hidden="true" />
        <span class="text-sm">{{ t('location.suggested') }}</span>
        <button type="button" class="glass-press rounded-[13px]" :aria-label="suggested" @click="close({ icon: suggested })">
          <LocationIcon :icon="suggested" size="md" />
        </button>
      </div>

      <section :aria-label="t('location.catalog')">
        <ul class="grid grid-cols-6 gap-2 sm:grid-cols-9">
          <li v-for="d in catalog" :key="d.icon">
            <button type="button" class="glass-press grid w-full place-items-center rounded-[13px] p-1" :class="params?.icon === d.icon ? 'ring-2 ring-ring' : ''" :title="d.keywords.slice(0, 3).join(', ')" :aria-label="d.icon" @click="close({ icon: d.icon })">
              <LocationIcon :icon="d.icon" size="md" />
            </button>
          </li>
        </ul>
      </section>

      <section v-if="q.trim().length >= 2" class="space-y-2" :aria-label="t('location.iconify')">
        <h3 class="vibrancy flex items-center gap-2 text-xs font-semibold uppercase tracking-wide">
          Iconify <Loader2 v-if="searching || busy" class="size-3.5 animate-spin" aria-hidden="true" />
        </h3>
        <ul class="grid grid-cols-6 gap-2 sm:grid-cols-9">
          <li v-for="r in remote" :key="r.icon">
            <button type="button" class="glass-thin glass-press grid aspect-square w-full place-items-center rounded-[13px]" :title="r.icon" :aria-label="r.icon" :disabled="busy" @click="useIconify(r.icon)">
              <img :src="r.src" alt="" class="size-6 dark:invert">
            </button>
          </li>
        </ul>
        <p v-if="!searching && remote.length === 0" class="vibrancy text-sm">
          {{ t('common.noResults') }}
        </p>
      </section>
    </div>
  </Dialog>
</template>
