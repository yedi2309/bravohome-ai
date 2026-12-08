<script setup lang="ts">
import type { Component } from 'vue'
import {
  DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuSeparator, DropdownMenuTrigger,
} from 'reka-ui'

/** Menú desplegable de cristal. Un elemento `null` es un separador. */
export interface MenuItem {
  label: string
  icon?: Component
  destructive?: boolean
  disabled?: boolean
  onSelect: () => void
}

defineProps<{ items: readonly (MenuItem | null)[], align?: 'start' | 'end' }>()
</script>

<template>
  <DropdownMenuRoot>
    <DropdownMenuTrigger as-child>
      <slot />
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent
        :align="align ?? 'end'"
        :side-offset="8"
        class="liquid-glass-surface glass-selected z-50 min-w-48 rounded-3xl p-1.5 text-foreground data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95"
      >
        <template v-for="(item, i) in items" :key="i">
          <DropdownMenuSeparator v-if="item === null" class="mx-2 my-1 h-px bg-foreground/10" />
          <DropdownMenuItem
            v-else
            :disabled="item.disabled"
            class="flex cursor-pointer select-none items-center gap-2.5 rounded-2xl px-3 py-2 text-sm outline-none data-[disabled]:opacity-50 data-[highlighted]:bg-foreground/10"
            :class="item.destructive ? 'text-destructive' : ''"
            @select="item.onSelect()"
          >
            <component :is="item.icon" v-if="item.icon" class="size-4" aria-hidden="true" />
            {{ item.label }}
          </DropdownMenuItem>
        </template>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
</template>
