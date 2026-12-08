<script setup lang="ts">
import MeshBackground from '../components/App/MeshBackground.vue'
import Toaster from '../components/ui/sonner/Toaster.vue'

/** Layout sin navegación: /, /forgot-password, /reset-password, /scanner-ar. */
</script>

<template>
  <div class="relative min-h-dvh">
    <MeshBackground />
    <Toaster />
    <slot />
  </div>
</template>
