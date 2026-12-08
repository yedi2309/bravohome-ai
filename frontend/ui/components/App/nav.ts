import {
  Boxes, ClipboardList, FileStack, Home, LayoutTemplate, MapPin, Printer, Search, Settings, Tags, User, Users, Wrench,
} from 'lucide-vue-next'
import type { Component } from 'vue'

/** Destinos de navegación del dock y de la Command Palette. */
export interface NavEntry {
  to: string
  label: string
  icon: Component
  /** Visible en el dock principal (el resto va a la hoja "Más"). */
  primary?: boolean
  ownerOnly?: boolean
}

export const NAV: readonly NavEntry[] = [
  { to: '/home', label: 'nav.home', icon: Home, primary: true },
  { to: '/search', label: 'nav.search', icon: Search, primary: true },
  { to: '/locations', label: 'nav.locations', icon: MapPin, primary: true },
  { to: '/tags', label: 'nav.tags', icon: Tags, primary: true },
  { to: '/maintenance', label: 'nav.maintenance', icon: Wrench },
  { to: '/templates', label: 'nav.templates', icon: FileStack },
  { to: '/label-templates', label: 'nav.labelTemplates', icon: LayoutTemplate },
  { to: '/reports/label-generator', label: 'nav.labelGenerator', icon: Printer },
  { to: '/collection/members', label: 'nav.collection', icon: Users },
  { to: '/collection/entity-types', label: 'nav.entityTypes', icon: Boxes },
  { to: '/collection/tools', label: 'nav.tools', icon: ClipboardList },
  { to: '/collection/settings', label: 'nav.collectionSettings', icon: Settings, ownerOnly: true },
  { to: '/profile', label: 'nav.profile', icon: User },
]

/** Pestaña activa: coincidencia exacta o por prefijo de sección. */
export function isActive(current: string, to: string): boolean {
  if (current === to) return true
  const section: Record<string, string[]> = {
    '/search': ['/item/', '/assets/'],
    '/locations': ['/location/'],
    '/tags': ['/tag/'],
    '/templates': ['/template/'],
    '/label-templates': ['/label-templates/'],
    '/collection/members': ['/collection/'],
  }
  return (section[to] ?? []).some(p => current.startsWith(p))
}
