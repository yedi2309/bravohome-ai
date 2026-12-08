<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useTagStore } from '../../../application/stores/tag-store'
import { readableTextOn } from '../../../domain/color'
import { checkPlacement, validateTagColor } from '../../../domain/tags'
import { GENERIC_ICONS, MDI_ICONS } from '../Location/icon-map'
import { Field } from '../ui/field'
import { Input } from '../ui/input'
import { Select } from '../ui/select'
import { Textarea } from '../ui/textarea'

/**
 * Formulario de etiqueta (/tag/:id y diálogo de creación): color con
 * contraste WCAG para el texto, icono y padre sin ciclos ni más de 5 niveles
 * (los padres inválidos se deshabilitan, `domain/tags.ts`).
 */
export interface TagDraft { name: string, description: string, color: string, icon: string, parentId: string | null }

const props = defineProps<{ selfId: string | null }>()
const model = defineModel<TagDraft>({ required: true })
const { t } = useI18n()
const store = useTagStore()
onMounted(() => void store.ensure().catch(() => undefined))

const parents = computed(() => [
  { value: '' as string, label: t('tag.noParent') },
  ...store.allTags.filter(x => x.id !== props.selfId).map(x => ({
    value: x.id,
    label: [...store.getAncestors(x.id)].reverse().map(a => a.name).concat(x.name).join(' › '),
    disabled: !checkPlacement(props.selfId, x.id, store.parents).ok,
  })),
])
const parent = computed({
  get: () => model.value.parentId ?? '',
  set: (v: string) => { model.value = { ...model.value, parentId: v || null } },
})
const colorError = computed(() => {
  const v = validateTagColor(model.value.color)
  return v.ok ? null : t('tag.invalidColor')
})
const PALETTE = ['#1B365D', '#2563EB', '#0EA5E9', '#14B8A6', '#22C55E', '#EAB308', '#F97316', '#EF4444', '#EC4899', '#8B5CF6', '#64748B', '#111111']
</script>

<template>
  <div class="space-y-4">
    <Field :label="t('common.name')" for="tag-name">
      <Input id="tag-name" v-model="model.name" required maxlength="255" autocomplete="off" />
    </Field>
    <Field :label="t('tag.parent')" for="tag-parent">
      <Select id="tag-parent" v-model="parent" :options="parents" />
    </Field>
    <Field :label="t('tag.color')" for="tag-color" :error="colorError">
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-for="c in PALETTE"
          :key="c"
          type="button"
          class="glass-press size-8 rounded-full ring-offset-2 ring-offset-background"
          :class="model.color.toUpperCase() === c ? 'ring-2 ring-ring' : ''"
          :style="{ backgroundColor: c }"
          :aria-label="c"
          @click="model.color = c"
        />
        <Input id="tag-color" v-model="model.color" placeholder="#1B365D" class="w-32 font-mono" maxlength="7" />
        <button type="button" class="text-xs text-primary hover:underline" @click="model.color = ''">
          {{ t('common.none') }}
        </button>
      </div>
    </Field>
    <div class="flex items-center gap-3">
      <span class="vibrancy text-xs">{{ t('common.preview') }}</span>
      <span class="rounded-full px-3 py-1 text-sm font-medium" :class="model.color ? '' : 'glass-thin'" :style="model.color && !colorError ? { backgroundColor: model.color, color: readableTextOn(model.color) } : undefined">
        {{ model.name || t('tag.sample') }}
      </span>
    </div>
    <Field :label="t('common.icon')">
      <div class="grid max-h-40 grid-cols-8 gap-1.5 overflow-y-auto sm:grid-cols-10" role="radiogroup" :aria-label="t('common.icon')">
        <button
          type="button"
          role="radio"
          :aria-checked="!model.icon"
          class="glass-thin glass-press grid aspect-square place-items-center rounded-xl text-xs"
          :class="!model.icon ? 'glass-selected ring-2 ring-ring' : ''"
          @click="model.icon = ''"
        >
          —
        </button>
        <button
          v-for="name in GENERIC_ICONS"
          :key="name"
          type="button"
          role="radio"
          :aria-checked="model.icon === name"
          :aria-label="name"
          class="glass-thin glass-press grid aspect-square place-items-center rounded-xl"
          :class="model.icon === name ? 'glass-selected ring-2 ring-ring' : ''"
          @click="model.icon = name"
        >
          <component :is="MDI_ICONS[name]" class="size-5" aria-hidden="true" />
        </button>
      </div>
    </Field>
    <Field :label="t('common.description')" for="tag-desc">
      <Textarea id="tag-desc" v-model="model.description" :rows="3" maxlength="1000" />
    </Field>
  </div>
</template>
