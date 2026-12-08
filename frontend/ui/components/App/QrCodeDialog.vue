<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { useDialog } from '../../composables/use-dialogs'
import { Dialog } from '../ui/dialog'

/** QR de la URL de una entidad, generado por el backend (/v1/qrcode). */
const { t } = useI18n()
const api = useUserApi()
const { open, params } = useDialog('qr-code')
const src = computed(() => (params.value ? api.labelTemplates.qrCodeUrl(params.value.url) : ''))
</script>

<template>
  <Dialog v-model:open="open" :title="t('qr.title')" :description="params?.title" size="sm">
    <div class="flex flex-col items-center gap-3 py-2">
      <img v-if="src" :src="src" :alt="t('qr.alt', { name: params?.title ?? '' })" class="size-64 rounded-3xl bg-white p-3">
      <a :href="src" download="qr.png" class="text-sm text-primary underline-offset-4 hover:underline">{{ t('common.download') }}</a>
      <p class="vibrancy break-all text-center text-xs">
        {{ params?.url }}
      </p>
    </div>
  </Dialog>
</template>
