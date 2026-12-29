import { IntlMessageFormat } from 'intl-messageformat'
import { createI18n, type MessageCompiler, type MessageContext } from 'vue-i18n'
import en from '../../locales/en.json'
import es from '../../locales/es.json'

/**
 * vue-i18n con mensajes ICU MessageFormat compilados por intl-messageformat
 * (plurales, select y formatos de número/fecha del CLDR). El compilador no
 * usa eval ni new Function, así que funciona con una CSP estricta.
 *
 * Fase 7 incluye `es` y `en`; el resto de los 44 locales se añaden en
 * locales/ y en SUPPORTED_LOCALES (fase de relleno del plan).
 */
export type MessageSchema = typeof en

export const SUPPORTED_LOCALES = ['es', 'en'] as const
export type SupportedLocale = (typeof SUPPORTED_LOCALES)[number]
export const FALLBACK_LOCALE: SupportedLocale = 'en'
/** Idioma inicial si el usuario no ha elegido otro: español, sea cual sea el del navegador. */
export const DEFAULT_LOCALE: SupportedLocale = 'es'

const cache = new Map<string, IntlMessageFormat>()

export const icuCompiler: MessageCompiler = (message, { locale, key, onError }) => {
  if (typeof message !== 'string') {
    onError?.(new Error(`unsupported message AST for ${key}`) as never)
    return () => key
  }
  const id = `${locale}\u0000${message}`
  let formatter = cache.get(id)
  if (!formatter) {
    try {
      formatter = new IntlMessageFormat(message, locale)
    }
    catch (err) {
      onError?.(err as never)
      return () => key
    }
    cache.set(id, formatter)
  }
  const f = formatter
  return (ctx: MessageContext) => f.format(ctx.values as Record<string, string | number | boolean | Date>) as string
}

export function createAppI18n(locale: SupportedLocale) {
  return createI18n<[MessageSchema], SupportedLocale, false>({
    legacy: false,
    globalInjection: true,
    locale,
    fallbackLocale: FALLBACK_LOCALE,
    messages: { en, es },
    messageCompiler: icuCompiler,
    missingWarn: false,
    fallbackWarn: false,
  })
}
