<script setup lang="ts">
import { X } from 'lucide-vue-next'
import {
  DialogClose, DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle,
} from 'reka-ui'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { cn } from '../../../lib/utils'

/**
 * Modal de cristal (sección 5.5): squircle de 32px, translucidez más opaca
 * que el fondo (profundidad líquida) y apertura con curva de resorte. En
 * móvil se ancla abajo como una hoja.
 */
const props = withDefaults(defineProps<{
  title: string
  description?: string
  size?: 'sm' | 'md' | 'lg' | 'xl' | 'full'
  class?: string
  /** Oculta visualmente el título (sigue disponible para lectores). */
  hideTitle?: boolean
}>(), { description: undefined, size: 'md', class: undefined })

const open = defineModel<boolean>('open', { default: false })
const { t } = useI18n()

const width = computed(() => ({
  sm: 'md:max-w-sm', md: 'md:max-w-lg', lg: 'md:max-w-2xl', xl: 'md:max-w-4xl', full: 'md:max-w-6xl',
}[props.size]))
</script>

<template>
  <DialogRoot v-model:open="open">
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-50 bg-black/25 backdrop-blur-[2px] data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=closed]:animate-out data-[state=closed]:fade-out-0" />
      <DialogContent
        :class="cn(
          'liquid-glass-surface glass-selected fixed z-50 flex max-h-[92dvh] w-full flex-col gap-4 overflow-hidden p-5 text-foreground outline-none',
          'inset-x-0 bottom-0 rounded-b-none rounded-t-[32px] pb-[max(1.25rem,env(safe-area-inset-bottom))]',
          'md:inset-x-auto md:bottom-auto md:left-1/2 md:top-1/2 md:-translate-x-1/2 md:-translate-y-1/2 md:rounded-[32px] md:p-6',
          'data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:slide-in-from-bottom-8 md:data-[state=open]:slide-in-from-bottom-0 md:data-[state=open]:zoom-in-95',
          'data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:duration-300 data-[state=open]:ease-spring',
          width,
          props.class,
        )"
      >
        <header class="flex items-start justify-between gap-4">
          <div class="min-w-0 space-y-1" :class="hideTitle ? 'sr-only' : ''">
            <DialogTitle class="text-xl font-semibold tracking-tightest">
              {{ title }}
            </DialogTitle>
            <DialogDescription v-if="description" class="vibrancy text-sm">
              {{ description }}
            </DialogDescription>
          </div>
          <DialogDescription v-if="!description" class="sr-only">
            {{ title }}
          </DialogDescription>
          <DialogClose
            class="glass liquid-glass-pill ml-auto grid size-9 shrink-0 place-items-center"
            :aria-label="t('common.close')"
          >
            <X class="size-4" aria-hidden="true" />
          </DialogClose>
        </header>
        <div class="-mx-1 min-h-0 flex-1 overflow-y-auto px-1">
          <slot />
        </div>
        <footer v-if="$slots.footer" class="flex flex-wrap items-center justify-end gap-2">
          <slot name="footer" />
        </footer>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
