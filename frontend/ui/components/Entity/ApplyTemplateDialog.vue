<script setup lang="ts">
import { FileStack } from 'lucide-vue-next'
import { shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { TemplateResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useDialog } from '../../composables/use-dialogs'
import { Dialog } from '../ui/dialog'

/** Elegir una plantilla de artículo para rellenar el formulario. */
const { t } = useI18n()
const api = useUserApi()
const { open, close } = useDialog('apply-template')
const list = shallowRef<TemplateResponse[]>([])
watch(open, async (v) => {
  if (v) list.value = await api.templates.list().catch(() => [])
})
</script>

<template>
  <Dialog v-model:open="open" :title="t('template.apply')" size="sm">
    <ul class="space-y-1.5">
      <li v-for="tp in list" :key="tp.id">
        <button type="button" class="glass-thin glass-press flex w-full items-center gap-3 rounded-2xl px-4 py-3 text-left" @click="close({ templateId: tp.id })">
          <FileStack class="size-4 opacity-70" aria-hidden="true" />
          <span class="min-w-0 flex-1">
            <span class="block truncate font-medium">{{ tp.name }}</span>
            <span v-if="tp.description" class="vibrancy block truncate text-xs">{{ tp.description }}</span>
          </span>
        </button>
      </li>
      <li v-if="list.length === 0" class="vibrancy py-6 text-center text-sm">
        {{ t('template.none') }}
      </li>
    </ul>
  </Dialog>
</template>
