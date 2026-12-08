<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useTagStore } from '../../../application/stores/tag-store'
import { useDialog } from '../../composables/use-dialogs'
import LocationSelect from '../Location/Select.vue'
import MaintenanceEntryDialog from '../Maintenance/EntryDialog.vue'
import TagMultiSelect from '../Tag/MultiSelect.vue'
import { Button } from '../ui/button'
import { Dialog } from '../ui/dialog'
import { Field } from '../ui/field'

/** Diálogos de acciones masivas: mover, etiquetas, mantenimiento y exportar. */
const { t } = useI18n()
const tags = useTagStore()

const mv = useDialog('bulk-move')
const location = ref<string | null>(null)
watch(mv.open, (v) => {
  if (v) location.value = null
})

const bt = useDialog('bulk-tags')
const add = ref<string[]>([])
const remove = ref<string[]>([])
watch(bt.open, (v) => {
  if (v) {
    add.value = []
    remove.value = []
  }
})

const ex = useDialog('bulk-export')
</script>

<template>
  <Dialog v-model:open="mv.open.value" :title="t('bulk.moveTitle', { count: mv.params.value?.count ?? 0 })" size="sm">
    <Field :label="t('entity.location')" for="bulk-loc">
      <LocationSelect id="bulk-loc" v-model="location" />
    </Field>
    <template #footer>
      <Button variant="secondary" @click="mv.close()">
        {{ t('common.cancel') }}
      </Button>
      <Button :disabled="!location" @click="mv.close({ locationId: location! })">
        {{ t('bulk.move') }}
      </Button>
    </template>
  </Dialog>

  <Dialog v-model:open="bt.open.value" :title="t('bulk.tagsTitle')" size="md">
    <div class="space-y-4">
      <p v-if="bt.params.value?.common.length" class="vibrancy text-xs">
        {{ t('bulk.commonTags', { tags: bt.params.value.common.map(id => tags.byId.get(id)?.name).filter(Boolean).join(', ') }) }}
      </p>
      <Field :label="t('bulk.addTags')" for="bulk-add">
        <TagMultiSelect id="bulk-add" v-model="add" />
      </Field>
      <Field :label="t('bulk.removeTags')" for="bulk-remove">
        <TagMultiSelect id="bulk-remove" v-model="remove" :allow-create="false" />
      </Field>
    </div>
    <template #footer>
      <Button variant="secondary" @click="bt.close()">
        {{ t('common.cancel') }}
      </Button>
      <Button :disabled="!add.length && !remove.length" @click="bt.close({ add, remove })">
        {{ t('common.apply') }}
      </Button>
    </template>
  </Dialog>

  <MaintenanceEntryDialog id="bulk-maintenance" />

  <Dialog v-model:open="ex.open.value" :title="t('bulk.exportTitle', { count: ex.params.value?.count ?? 0 })" :description="t('bulk.exportHelp')" size="sm">
    <div class="grid grid-cols-2 gap-3">
      <Button variant="glass" size="lg" @click="ex.close({ format: 'csv' })">
        CSV
      </Button>
      <Button variant="glass" size="lg" @click="ex.close({ format: 'json' })">
        JSON
      </Button>
    </div>
  </Dialog>
</template>
