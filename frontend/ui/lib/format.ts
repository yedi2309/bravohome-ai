import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useCollections } from '../../application/composables/use-collections'
import { usePreferences } from '../../application/composables/use-view-preferences-sync'

/**
 * Formatos de número, moneda y fecha con el locale de formato del usuario
 * (`overrideFormatLocale`) o, si no lo fijó, el de la interfaz, y la moneda
 * de la colección activa.
 */
export function useFormat() {
  const { locale } = useI18n()
  const prefs = usePreferences()
  const { active } = useCollections()
  const fmtLocale = computed(() => prefs.value.overrideFormatLocale ?? locale.value)
  const currency = computed(() => active.value?.currency || 'EUR')

  function money(v: number | null | undefined, code?: string): string {
    if (v === null || v === undefined) return '—'
    try {
      return new Intl.NumberFormat(fmtLocale.value, { style: 'currency', currency: code || currency.value }).format(v)
    }
    catch {
      return v.toFixed(2)
    }
  }

  function number(v: number): string {
    return new Intl.NumberFormat(fmtLocale.value).format(v)
  }

  /** Fecha "YYYY-MM-DD" o ISO; vacía o la fecha cero -> "—". */
  function date(v: string | null | undefined, style: 'short' | 'medium' | 'long' = 'medium'): string {
    if (!v || v.startsWith('0001-01-01')) return '—'
    const d = /^\d{4}-\d{2}-\d{2}$/.test(v) ? new Date(`${v}T00:00:00`) : new Date(v)
    if (Number.isNaN(d.getTime())) return '—'
    return new Intl.DateTimeFormat(fmtLocale.value, { dateStyle: style }).format(d)
  }

  function relative(v: string): string {
    const d = new Date(v)
    if (Number.isNaN(d.getTime())) return '—'
    const diff = (d.getTime() - Date.now()) / 1000
    const rtf = new Intl.RelativeTimeFormat(fmtLocale.value, { numeric: 'auto' })
    const units: [Intl.RelativeTimeFormatUnit, number][] = [['year', 31536000], ['month', 2592000], ['day', 86400], ['hour', 3600], ['minute', 60]]
    for (const [unit, s] of units) {
      if (Math.abs(diff) >= s) return rtf.format(Math.round(diff / s), unit)
    }
    return rtf.format(Math.round(diff), 'second')
  }

  return { money, number, date, relative, currency, fmtLocale }
}
