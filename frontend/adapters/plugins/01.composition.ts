import { defineNuxtPlugin, navigateTo } from '#app'
import { watch } from 'vue'
import {
  createPreferencesSync, provideViewPreferencesSync, type PreferencesSync,
} from '../../application/composables/use-view-preferences-sync'
import { bindStoresToServerEvents, resetCollectionStores } from '../../application/composables/use-store-events'
import { providePorts } from '../../application/container'
import { COOKIE_ATTACHMENT_TOKEN, clearSessionFlag, hasSession, readCookie } from '../browser/cookies'
import { createLocalStorage } from '../browser/local-storage'
import { applyTheme } from '../browser/theme-dom'
import { createServerEvents, provideServerEvents } from '../composables/use-server-events'
import { createUserApi, provideUserApi } from '../composables/use-user-api'
import { createCollectionsGateway, createSettingsGateway, createTaxonomyGateway } from '../gateways'

/**
 * Composition root del frontend: crea los adaptadores (HTTP, WebSocket,
 * localStorage), los registra como puertos de la capa de aplicación y conecta
 * el tema, la colección activa y el WebSocket con las preferencias.
 */
export default defineNuxtPlugin({
  name: 'bravohome:composition',
  // Sin enforce: 'pre'. Los plugins de módulos (Pinia) ya están instalados.
  setup() {
    const storage = createLocalStorage()
    const events = createServerEvents({ attachmentToken: () => readCookie(COOKIE_ATTACHMENT_TOKEN) })
    // La sincronización se crea después del cliente HTTP, que la necesita
    // para leer la colección activa (X-Tenant).
    let sync: PreferencesSync | null = null

    const api = createUserApi({
      tenant: () => sync?.prefs.value.collectionId ?? null,
      onUnauthorized: () => {
        // 401 global: la sesión ya no es válida (revocada o caducada).
        clearSessionFlag()
        events.disconnect()
        sync?.stop()
        void navigateTo('/')
      },
      onForbidden: () => {
        // 403 global: sin acceso a la colección activa; se olvida.
        if (sync) sync.prefs.value.collectionId = null
      },
    })

    providePorts({
      taxonomy: createTaxonomyGateway(api),
      collections: createCollectionsGateway(api),
      settings: createSettingsGateway(api),
      storage,
      events,
    })
    sync = createPreferencesSync({ settings: createSettingsGateway(api), storage, events })
    provideViewPreferencesSync(sync)
    provideUserApi(api)
    provideServerEvents(events)
    bindStoresToServerEvents()

    const prefs = sync.prefs
    watch(() => prefs.value.theme, id => applyTheme(id), { immediate: true })
    watch(() => prefs.value.collectionId, (id, old) => {
      if (old !== undefined && id !== old) resetCollectionStores()
      events.connect(hasSession() ? id : null)
    }, { immediate: true })

    if (hasSession()) {
      // Errores de red: se reintenta con el siguiente user.mutation o recarga.
      void sync.start().catch(() => undefined)
    }
  },
})
