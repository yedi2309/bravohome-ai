<script setup lang="ts">
import { Download, ExternalLink, FileText, Link, Paperclip, Pencil, Receipt, ShieldCheck, Star, Trash2, Upload } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AttachmentKind } from '../../../adapters/api/classes/items'
import type { AttachmentResponse, EntityResponse } from '../../../adapters/api/types/data-contracts'
import { useUserApi } from '../../../adapters/composables/use-user-api'
import { isExternalLink } from '../../../domain/attachments'
import { openDialog } from '../../composables/use-dialogs'
import { notifyError } from '../../lib/notify'
import { Button } from '../ui/button'
import { Select } from '../ui/select'

/** Adjuntos clasificados en 5 tipos (foto, manual, garantía, recibo y otros). */
const props = defineProps<{ entity: EntityResponse }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const api = useUserApi()
const KINDS: AttachmentKind[] = ['photo', 'manual', 'warranty', 'receipt', 'attachment']
const ICONS = { photo: Star, manual: FileText, warranty: ShieldCheck, receipt: Receipt, attachment: Paperclip }
const kind = ref<AttachmentKind>('photo')
const busy = ref(false)

const groups = computed(() => KINDS.map(k => ({ kind: k, items: props.entity.attachments.filter(a => a.type === k) })).filter(g => g.items.length))

async function upload(e: Event) {
  const input = e.target as HTMLInputElement
  const files = [...(input.files ?? [])].slice(0, 20)
  input.value = ''
  busy.value = true
  try {
    for (const f of files) await api.items.uploadAttachment(props.entity.id, f, { type: kind.value, name: f.name })
    emit('changed')
  }
  catch (err) {
    notifyError(t, err)
  }
  finally {
    busy.value = false
  }
}

/**
 * Guarda un enlace externo. El backend lo crea como "otros"; si se eligió
 * otro tipo, se cambia después (si eso falla, el enlace queda en "otros").
 */
async function addLink() {
  const r = await openDialog('attachment-link', { type: kind.value === 'photo' ? 'manual' : kind.value })
  if (!r) return
  busy.value = true
  try {
    const a = await api.items.addExternalAttachment(props.entity.id, { url: r.url, title: r.title || undefined })
    if (r.type !== a.type) await api.items.updateAttachment(props.entity.id, a.id, { title: a.title, type: r.type, primary: false })
    emit('changed')
  }
  catch (err) {
    notifyError(t, err)
    emit('changed')
  }
  finally {
    busy.value = false
  }
}

async function edit(a: AttachmentResponse) {
  const r = await openDialog('attachment-edit', { title: a.title, type: a.type, primary: a.primary, isPhoto: a.mimeType.startsWith('image/') })
  if (!r) return
  try {
    await api.items.updateAttachment(props.entity.id, a.id, r)
    emit('changed')
  }
  catch (err) {
    notifyError(t, err)
  }
}

async function remove(a: AttachmentResponse) {
  const ok = await openDialog('confirm', { title: t('attachments.deleteTitle'), message: a.title, destructive: true, confirm: t('common.delete') })
  if (!ok) return
  try {
    await api.items.deleteAttachment(props.entity.id, a.id)
    emit('changed')
  }
  catch (err) {
    notifyError(t, err)
  }
}
</script>

<template>
  <section class="liquid-glass-surface space-y-4 p-5" :aria-label="t('attachments.title')">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-lg font-semibold">
        {{ t('attachments.title') }}
      </h2>
      <div class="flex items-center gap-2">
        <Select v-model="kind" :options="KINDS.map(k => ({ value: k, label: t(`attachments.kinds.${k}`) }))" class="w-40" :aria-label="t('attachments.kind')" />
        <label class="glass liquid-glass-pill inline-flex h-10 cursor-pointer items-center gap-2 px-4 text-sm font-medium" :class="busy ? 'pointer-events-none opacity-50' : ''">
          <Upload class="size-4" aria-hidden="true" /> {{ t('attachments.upload') }}
          <input type="file" multiple class="sr-only" :accept="kind === 'photo' ? 'image/*' : undefined" @change="upload">
        </label>
        <button type="button" class="glass liquid-glass-pill inline-flex h-10 items-center gap-2 px-4 text-sm font-medium disabled:pointer-events-none disabled:opacity-50" :disabled="busy" data-testid="attachment-add-link" @click="addLink">
          <Link class="size-4" aria-hidden="true" /> {{ t('attachments.addLink') }}
        </button>
      </div>
    </div>
    <p v-if="groups.length === 0" class="vibrancy text-sm">
      {{ t('attachments.none') }}
    </p>
    <div v-for="g in groups" :key="g.kind" class="space-y-1.5">
      <h3 class="vibrancy flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide">
        <component :is="ICONS[g.kind]" class="size-3.5" aria-hidden="true" /> {{ t(`attachments.kinds.${g.kind}`) }}
      </h3>
      <ul class="space-y-1">
        <li v-for="a in g.items" :key="a.id" class="glass-thin flex items-center gap-2 rounded-2xl py-1.5 pl-3 pr-1.5">
          <Link v-if="isExternalLink(a.mimeType)" class="vibrancy size-3.5 shrink-0" :aria-label="t('attachments.link')" />
          <span class="min-w-0 flex-1 truncate text-sm">{{ a.title || a.id }}</span>
          <Star v-if="a.primary" class="size-3.5 fill-yellow-400 text-yellow-500" :aria-label="t('photos.primary')" />
          <!-- Un enlace se abre con la misma ruta: el backend responde 302 a su URL. -->
          <Button as="a" :href="api.items.attachmentUrl(entity.id, a.id)" target="_blank" rel="noopener noreferrer" variant="ghost" size="icon" class="size-8" :aria-label="isExternalLink(a.mimeType) ? t('attachments.openLink') : t('common.download')">
            <ExternalLink v-if="isExternalLink(a.mimeType)" aria-hidden="true" />
            <Download v-else aria-hidden="true" />
          </Button>
          <Button variant="ghost" size="icon" class="size-8" :aria-label="t('common.edit')" @click="edit(a)">
            <Pencil aria-hidden="true" />
          </Button>
          <Button variant="ghost" size="icon" class="size-8 text-destructive" :aria-label="t('common.delete')" @click="remove(a)">
            <Trash2 aria-hidden="true" />
          </Button>
        </li>
      </ul>
    </div>
  </section>
</template>
