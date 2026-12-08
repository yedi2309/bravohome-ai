<script setup lang="ts">
import { DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'

/** Hoja inferior de cristal (acciones secundarias del dock en móvil). */
defineProps<{ title: string }>()
const open = defineModel<boolean>('open', { default: false })
</script>

<template>
  <DialogRoot v-model:open="open">
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-50 bg-black/20 data-[state=open]:animate-in data-[state=open]:fade-in-0" />
      <DialogContent
        class="liquid-glass-surface glass-selected fixed inset-x-2 bottom-2 z-50 max-h-[80dvh] overflow-y-auto rounded-[32px] p-4 pb-[max(1rem,env(safe-area-inset-bottom))] text-foreground outline-none data-[state=open]:animate-in data-[state=open]:slide-in-from-bottom-10 data-[state=open]:duration-300 data-[state=open]:ease-spring"
      >
        <div class="mx-auto mb-3 h-1.5 w-10 rounded-full bg-foreground/20" aria-hidden="true" />
        <DialogTitle class="mb-2 px-2 text-sm font-semibold tracking-tighter">
          {{ title }}
        </DialogTitle>
        <DialogDescription class="sr-only">
          {{ title }}
        </DialogDescription>
        <slot />
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
