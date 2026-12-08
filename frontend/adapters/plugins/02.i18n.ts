import { defineNuxtPlugin } from '#app'
import { watch } from 'vue'
import { usePreferences } from '../../application/composables/use-view-preferences-sync'
import { resolveLocale } from '../../shared/locale'
import { createAppI18n, FALLBACK_LOCALE, SUPPORTED_LOCALES, type SupportedLocale } from '../i18n/create-i18n'

/** Instala vue-i18n y sigue el idioma de las preferencias (sección 5.4.7). */
export default defineNuxtPlugin({
  name: 'bravohome:i18n',
  dependsOn: ['bravohome:composition'],
  setup(nuxtApp) {
    const prefs = usePreferences()
    const pick = () => resolveLocale(
      prefs.value.language, globalThis.navigator?.languages ?? [], SUPPORTED_LOCALES, FALLBACK_LOCALE,
    ) as SupportedLocale
    const i18n = createAppI18n(pick())
    nuxtApp.vueApp.use(i18n)
    watch(() => prefs.value.language, () => {
      const locale = pick()
      i18n.global.locale.value = locale
      document.documentElement.lang = locale
    }, { immediate: true })
  },
})
