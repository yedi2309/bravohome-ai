<script setup lang="ts">
import { definePageMeta, navigateTo } from '#imports'

/** /label/:id -> /tag/:id (308 en el servidor). */
definePageMeta({ middleware: [to => navigateTo(`/tag/${String(to.params.id)}`, { redirectCode: 308, replace: true })] })
</script>

<template>
  <div />
</template>
