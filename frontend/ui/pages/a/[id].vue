<script setup lang="ts">
import { definePageMeta, navigateTo } from '#imports'

/** /a/:id -> /assets/:id (301 en el servidor). URL corta de los QR. */
definePageMeta({ middleware: [to => navigateTo(`/assets/${encodeURIComponent(String(to.params.id))}`, { redirectCode: 301, replace: true })] })
</script>

<template>
  <div />
</template>
