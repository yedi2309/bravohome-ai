import { useI18n } from 'vue-i18n'
import { navigateTo } from '#imports'
import type { EntityResponse } from '../../adapters/api/types/data-contracts'
import { useUserApi } from '../../adapters/composables/use-user-api'
import { usePreferences } from '../../application/composables/use-view-preferences-sync'
import { entityPath } from '../../domain/scan'
import { notifyError, notifySuccess } from '../lib/notify'
import { openDialog } from './use-dialogs'

/** Acciones de la ficha de una entidad (artículo o ubicación). */
export function useEntityActions() {
  const { t } = useI18n()
  const api = useUserApi()
  const prefs = usePreferences()

  /** Duplica con las opciones por defecto; con Shift, pide opciones temporales. */
  async function duplicate(e: EntityResponse, ev?: MouseEvent) {
    let opts = { ...prefs.value.duplicate }
    if (ev?.shiftKey) {
      const r = await openDialog('duplicate-options', { name: e.name })
      if (!r) return
      const { remember, ...rest } = r
      opts = rest
      if (remember) prefs.value.duplicate = rest
    }
    try {
      const copy = await api.items.duplicate(e.id, opts)
      notifySuccess(t('entity.duplicated', { name: copy.name }))
      await navigateTo(entityPath(copy))
    }
    catch (err) {
      notifyError(t, err)
    }
  }

  async function remove(e: EntityResponse) {
    const ok = await openDialog('confirm', {
      title: t('entity.deleteTitle', { name: e.name }), message: t('entity.deleteMessage'), destructive: true, confirm: t('common.delete'),
    })
    if (!ok) return
    try {
      await api.items.delete(e.id)
      notifySuccess(t('entity.deleted', { name: e.name }))
      await navigateTo(e.isLocation ? '/locations' : '/search')
    }
    catch (err) {
      notifyError(t, err)
    }
  }

  async function toggleArchive(e: EntityResponse) {
    try {
      await api.items.patch(e.id, { archived: !e.archived })
    }
    catch (err) {
      notifyError(t, err)
    }
  }

  /** Guarda el artículo como plantilla (valores por defecto y campos). */
  async function saveAsTemplate(e: EntityResponse) {
    try {
      const tp = await api.templates.create({
        name: e.name, description: e.description, defaultName: e.name, defaultDescription: e.description,
        defaultManufacturer: e.manufacturer, defaultModelNumber: e.modelNumber, defaultQuantity: e.quantity,
        defaultInsured: e.insured, defaultLifetimeWarranty: e.lifetimeWarranty, defaultWarrantyDetails: e.warrantyDetails,
        defaultLocationId: e.parentId, defaultTagIds: e.tagIds, notes: e.notes,
        fields: e.fields.map(f => ({ name: f.name, description: f.description, type: (['text', 'number', 'boolean', 'time'] as const).find(x => x === f.type) ?? 'text', textValue: f.textValue, numberValue: f.numberValue, booleanValue: f.booleanValue, timeValue: f.timeValue })),
      })
      notifySuccess(t('template.saved', { name: tp.name }))
      await navigateTo(`/template/${tp.id}`)
    }
    catch (err) {
      notifyError(t, err)
    }
  }

  function showQr(e: EntityResponse) {
    const path = e.assetId ? `/a/${e.assetId}` : entityPath(e)
    void openDialog('qr-code', { url: `${location.origin}${path}`, title: e.name })
  }

  function print(e: EntityResponse) {
    void openDialog('print-label', { entityIds: [e.id], kind: e.isLocation ? 'location' : 'item' })
  }

  function printBle(e: EntityResponse) {
    void openDialog('ble-printer', { imageUrl: api.labelTemplates.quickLabelUrl(e.isLocation ? 'location' : 'item', e.id) })
  }

  return { duplicate, remove, toggleArchive, saveAsTemplate, showQr, print, printBle }
}
