<script setup lang="ts">
import { definePageMeta, navigateTo, useRoute } from '#imports'

/** /items -> /search (308 en el servidor; aquí, sustitución en el cliente). */
definePageMeta({ middleware: [() => navigateTo({ path: '/search', query: useRoute().query }, { redirectCode: 308, replace: true })] })
</script>

<template>
  <div />
</template>
