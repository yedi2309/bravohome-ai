<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { navigateTo, useRoute, useRouter } from '#imports'
import { useSession } from '../../adapters/composables/use-session'
import { useServerEvents } from '../../adapters/composables/use-server-events'
import { useUserApi } from '../../adapters/composables/use-user-api'
import { useCollections } from '../../application/composables/use-collections'
import CommandPalette from '../components/App/CommandPalette.vue'
import ConfirmDialog from '../components/App/ConfirmDialog.vue'
import CreateCollectionDialog from '../components/App/CreateCollectionDialog.vue'
import Dock from '../components/App/Dock.vue'
import HeaderBar from '../components/App/HeaderBar.vue'
import MeshBackground from '../components/App/MeshBackground.vue'
import QrCodeDialog from '../components/App/QrCodeDialog.vue'
import SwitchCollectionDialog from '../components/App/SwitchCollectionDialog.vue'
import BulkDialogs from '../components/Entity/BulkDialogs.vue'
import CreateModal from '../components/Entity/CreateModal.vue'
import PrintLabelDialog from '../components/Item/PrintLabelDialog.vue'
import MaintenanceEntryDialog from '../components/Maintenance/EntryDialog.vue'
import BarcodeModal from '../components/Item/BarcodeModal.vue'
import ProductResults from '../components/Item/ProductResults.vue'
import BlePrinterDialog from '../components/Printer/BlePrinterDialog.vue'
import ScannerModal from '../components/Scanner/ScannerModal.vue'
import TagCreateDialog from '../components/Tag/CreateDialog.vue'
import Toaster from '../components/ui/sonner/Toaster.vue'
import { notifyError, notifySuccess } from '../lib/notify'

/**
 * Shell autenticado (sección 5.2): fondo mesh-gradient, dock flotante en
 * píldora, cabecera de cristal, suscripción WebSocket global, auto-join de
 * invitaciones (`?token=`) y los 12 modales globales.
 */
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const api = useUserApi()
const session = useSession()
const collections = useCollections()

onMounted(async () => {
  // Estado público de la instancia (demo, impresión en servidor, OIDC).
  void session.ensureStatus().catch(() => undefined)
  const id = collections.active.value?.id ?? null
  if (id) useServerEvents().connect(id)
  const token = typeof route.query.token === 'string' ? route.query.token : null
  if (token) {
    const query = { ...route.query }
    delete query.token
    await router.replace({ query })
    try {
      const g = await api.group.acceptInvitation(token)
      await collections.reload()
      collections.select(g.id)
      notifySuccess(t('collection.joined', { name: g.name }))
    }
    catch (err) {
      notifyError(t, err)
    }
  }
})

async function logout() {
  await session.logout()
  await navigateTo('/')
}
</script>

<template>
  <div class="relative min-h-dvh pb-32 md:pb-12">
    <a href="#main" class="glass sr-only z-50 rounded-full px-4 py-2 focus:not-sr-only focus:fixed focus:left-4 focus:top-4">{{ t('a11y.skip') }}</a>
    <MeshBackground />
    <Toaster />
    <HeaderBar @logout="logout" />
    <Dock @logout="logout" />
    <main id="main" class="mx-auto w-full max-w-6xl px-3 pt-6 md:pl-24 md:pr-6 lg:pl-28 xl:max-w-[calc(72rem+7rem)]">
      <slot />
    </main>

    <!-- 12 modales globales -->
    <CommandPalette />
    <CreateModal kind="item" />
    <CreateModal kind="location" />
    <TagCreateDialog />
    <ScannerModal />
    <BarcodeModal />
    <ProductResults />
    <ConfirmDialog />
    <QrCodeDialog />
    <SwitchCollectionDialog />
    <CreateCollectionDialog />
    <BlePrinterDialog />

    <!-- Diálogos compartidos por varias vistas (una sola instancia) -->
    <BulkDialogs />
    <PrintLabelDialog />
    <MaintenanceEntryDialog id="create-maintenance" />
    <MaintenanceEntryDialog id="edit-maintenance" />
  </div>
</template>
