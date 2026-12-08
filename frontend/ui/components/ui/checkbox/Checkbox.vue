<script setup lang="ts">
/** Casilla nativa con el color primario del tema. */
defineProps<{ id?: string, label?: string, disabled?: boolean, indeterminate?: boolean }>()
const model = defineModel<boolean>({ default: false })
</script>

<template>
  <input
    :id="id"
    v-model="model"
    type="checkbox"
    :aria-label="label"
    :disabled="disabled"
    :indeterminate.prop="indeterminate"
    class="size-[1.15rem] shrink-0 cursor-pointer rounded-md accent-[hsl(var(--primary))] disabled:cursor-not-allowed"
  >
</template>
