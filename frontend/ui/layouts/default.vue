<script setup lang="ts">
import AppLogo from '../components/App/AppLogo.vue'
import MeshBackground from '../components/App/MeshBackground.vue'
import ThemeToggle from '../components/App/ThemeToggle.vue'
import Toaster from '../components/ui/sonner/Toaster.vue'

/**
 * Shell autenticado. Fase 7 aporta la base: fondo mesh-gradient, cabecera
 * flotante de cristal y conmutador Light/Dark Glass. El dock en píldora, la
 * búsqueda rápida, el escáner y los modales globales llegan en la Fase 8.
 */
</script>

<template>
  <div class="relative min-h-dvh pb-28 md:pb-10">
    <MeshBackground />
    <Toaster />
    <header class="sticky top-0 z-40 px-3 pt-3 md:px-6 md:pt-5">
      <div class="glass mx-auto flex h-14 max-w-6xl items-center justify-between rounded-full px-4">
        <AppLogo />
        <ThemeToggle />
      </div>
    </header>
    <main class="mx-auto w-full max-w-6xl px-3 pt-6 md:px-6">
      <slot />
    </main>
  </div>
</template>
