<script setup lang="ts">
import { LogOut, MoreHorizontal, Plus } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { useRoute } from '#imports'
import { useCollections } from '../../../application/composables/use-collections'
import { openDialog } from '../../composables/use-dialogs'
import { Sheet } from '../ui/sheet'
import { isActive, NAV } from './nav'

/**
 * Dock de navegación flotante en píldora (sección 5.5): abajo en móvil y
 * rail a la izquierda en escritorio, desacoplado de los bordes. La pestaña
 * activa lleva una cápsula interna de cristal iluminada; las acciones
 * secundarias van a una hoja.
 */
const emit = defineEmits<{ logout: [] }>()
const { t } = useI18n()
const route = useRoute()
const { isOwner } = useCollections()
const more = ref(false)

const primary = NAV.filter(n => n.primary)
const secondary = computed(() => NAV.filter(n => !n.primary && (!n.ownerOnly || isOwner.value)))
const activeInMore = computed(() => secondary.value.some(n => isActive(route.path, n.to)))
</script>

<template>
  <!-- Móvil: píldora inferior -->
  <nav
    :aria-label="t('nav.main')"
    class="glass fixed inset-x-3 bottom-[max(0.75rem,env(safe-area-inset-bottom))] z-40 mx-auto flex max-w-md items-center justify-between rounded-full p-1.5 md:hidden"
  >
    <NuxtLink
      v-for="n in primary"
      :key="n.to"
      :to="n.to"
      :aria-label="t(n.label)"
      :aria-current="isActive(route.path, n.to) ? 'page' : undefined"
      class="liquid-glass-pill flex h-12 flex-1 flex-col items-center justify-center gap-0.5 text-[10px] font-medium"
      :class="isActive(route.path, n.to) ? 'glass-selected text-primary' : 'text-foreground/75'"
    >
      <component :is="n.icon" class="size-5" aria-hidden="true" />
      <span>{{ t(n.label) }}</span>
    </NuxtLink>
    <button
      type="button"
      class="liquid-glass-pill mx-1 grid size-12 shrink-0 place-items-center bg-primary text-primary-foreground shadow-glass"
      :aria-label="t('actions.create')"
      @click="openDialog('command-palette')"
    >
      <Plus class="size-6" aria-hidden="true" />
    </button>
    <button
      type="button"
      class="liquid-glass-pill flex h-12 flex-1 flex-col items-center justify-center gap-0.5 text-[10px] font-medium"
      :class="activeInMore ? 'glass-selected text-primary' : 'text-foreground/75'"
      :aria-label="t('nav.more')"
      @click="more = true"
    >
      <MoreHorizontal class="size-5" aria-hidden="true" />
      <span>{{ t('nav.more') }}</span>
    </button>
  </nav>

  <Sheet v-model:open="more" :title="t('nav.more')">
    <ul class="grid grid-cols-3 gap-2">
      <li v-for="n in secondary" :key="n.to">
        <NuxtLink
          :to="n.to"
          class="glass-press flex flex-col items-center gap-1.5 rounded-3xl p-3 text-center text-xs font-medium"
          :class="isActive(route.path, n.to) ? 'glass-selected text-primary' : 'glass-thin'"
          @click="more = false"
        >
          <component :is="n.icon" class="size-5" aria-hidden="true" />
          {{ t(n.label) }}
        </NuxtLink>
      </li>
      <li>
        <button type="button" class="glass-thin glass-press flex w-full flex-col items-center gap-1.5 rounded-3xl p-3 text-xs font-medium text-destructive" @click="more = false; emit('logout')">
          <LogOut class="size-5" aria-hidden="true" />
          {{ t('auth.logout') }}
        </button>
      </li>
    </ul>
  </Sheet>

  <!-- Escritorio: rail flotante a la izquierda -->
  <nav
    :aria-label="t('nav.main')"
    class="glass fixed left-4 top-1/2 z-40 hidden max-h-[calc(100dvh-6rem)] -translate-y-1/2 flex-col gap-0.5 overflow-y-auto rounded-full p-1.5 md:flex lg:left-6"
  >
    <NuxtLink
      v-for="n in NAV.filter(x => !x.ownerOnly || isOwner)"
      :key="n.to"
      :to="n.to"
      :title="t(n.label)"
      :aria-label="t(n.label)"
      :aria-current="isActive(route.path, n.to) ? 'page' : undefined"
      class="liquid-glass-pill grid size-10 shrink-0 place-items-center"
      :class="isActive(route.path, n.to) ? 'glass-selected text-primary' : 'text-foreground/70 hover:text-foreground'"
    >
      <component :is="n.icon" class="size-5" aria-hidden="true" />
    </NuxtLink>
  </nav>
</template>
