<script setup lang="ts">
import { ChevronsUpDown, Command, LogOut, Plus, ScanLine, Search, User } from 'lucide-vue-next'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { navigateTo } from '#imports'
import { useSession } from '../../../adapters/composables/use-session'
import { useCollections } from '../../../application/composables/use-collections'
import { openDialog } from '../../composables/use-dialogs'
import { Button } from '../ui/button'
import { DropdownMenu } from '../ui/menu'
import AppLogo from './AppLogo.vue'
import ThemeToggle from './ThemeToggle.vue'

/**
 * Cabecera flotante de cristal (sección 5.2): colección activa, búsqueda
 * rápida, escáner, creación, conmutador Light/Dark Glass y menú de usuario.
 */
const emit = defineEmits<{ logout: [] }>()
const { t } = useI18n()
const { user } = useSession()
const { active } = useCollections()
const q = ref('')

function search() {
  const text = q.value.trim()
  q.value = ''
  void navigateTo({ path: '/search', query: text ? { q: text } : {} })
}
</script>

<template>
  <header class="sticky top-0 z-30 px-3 pt-[max(0.75rem,env(safe-area-inset-top))] md:pl-24 md:pr-6 md:pt-5 lg:pl-28">
    <div class="glass mx-auto flex h-14 max-w-6xl items-center gap-2 rounded-full pl-3 pr-2 md:gap-3">
      <NuxtLink to="/home" class="shrink-0" :aria-label="t('nav.home')">
        <AppLogo class="[&>span:last-child]:hidden sm:[&>span:last-child]:inline" />
      </NuxtLink>

      <button
        type="button"
        class="glass-thin liquid-glass-pill hidden max-w-[12rem] items-center gap-1.5 truncate px-3 py-1.5 text-xs font-medium sm:inline-flex"
        :aria-label="t('collection.switch')"
        @click="openDialog('switch-collection')"
      >
        <span class="truncate">{{ active?.name ?? t('collection.none') }}</span>
        <ChevronsUpDown class="size-3.5 shrink-0 opacity-60" aria-hidden="true" />
      </button>

      <form role="search" class="relative mx-auto hidden min-w-0 max-w-md flex-1 md:block" @submit.prevent="search">
        <Search class="pointer-events-none absolute left-3.5 top-1/2 size-4 -translate-y-1/2 opacity-60" aria-hidden="true" />
        <input
          v-model="q"
          type="search"
          :aria-label="t('common.search')"
          :placeholder="t('header.searchPlaceholder')"
          class="glass-thin h-10 w-full rounded-full pl-10 pr-16 text-sm placeholder:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring"
        >
        <kbd class="vibrancy pointer-events-none absolute right-3 top-1/2 hidden -translate-y-1/2 items-center gap-0.5 text-[10px] lg:inline-flex">
          <Command class="size-3" aria-hidden="true" />`
        </kbd>
      </form>

      <div class="ml-auto flex shrink-0 items-center gap-1.5 md:ml-0">
        <Button variant="ghost" size="icon" class="md:hidden" :aria-label="t('common.search')" @click="navigateTo('/search')">
          <Search aria-hidden="true" />
        </Button>
        <Button variant="ghost" size="icon" :aria-label="t('scanner.open')" @click="openDialog('scanner')">
          <ScanLine aria-hidden="true" />
        </Button>
        <Button size="icon" class="hidden md:inline-flex" :aria-label="t('actions.create')" @click="openDialog('command-palette')">
          <Plus aria-hidden="true" />
        </Button>
        <ThemeToggle />
        <DropdownMenu
          :items="[
            { label: user?.name ?? t('nav.profile'), icon: User, onSelect: () => navigateTo('/profile') },
            { label: t('collection.switch'), icon: ChevronsUpDown, onSelect: () => openDialog('switch-collection') },
            null,
            { label: t('auth.logout'), icon: LogOut, destructive: true, onSelect: () => emit('logout') },
          ]"
        >
          <button type="button" class="glass liquid-glass-pill grid size-10 place-items-center text-sm font-semibold" :aria-label="t('header.userMenu')">
            {{ (user?.name ?? '?').slice(0, 1).toUpperCase() }}
          </button>
        </DropdownMenu>
      </div>
    </div>
  </header>
</template>
