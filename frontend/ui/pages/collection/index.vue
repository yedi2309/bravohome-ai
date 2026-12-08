<script setup lang="ts">
import { definePageMeta, navigateTo } from '#imports'

definePageMeta({ middleware: [() => navigateTo('/collection/members', { replace: true })] })
</script>

<template>
  <div />
</template>
