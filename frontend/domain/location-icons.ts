import { fold } from './tree-state'

/**
 * Iconos de cristal de ubicación (sección 5.4.5): catálogo de iconos MDI con
 * palabras clave en varios idiomas para la auto-asignación por nombre
 * ("Cocina" -> mdi:countertop, "Garage" -> mdi:garage). Los nombres son los
 * de Iconify (`mdi:<name>`); la UI los dibuja con unplugin-icons.
 */
export interface LocationIconDef {
  readonly icon: string
  readonly keywords: readonly string[]
}

export const LOCATION_ICONS: readonly LocationIconDef[] = [
  { icon: 'mdi:home', keywords: ['home', 'house', 'casa', 'hogar', 'maison', 'haus', 'casa', 'vivienda'] },
  { icon: 'mdi:sofa', keywords: ['living', 'lounge', 'salon', 'salón', 'sala', 'wohnzimmer', 'soggiorno', 'sofa', 'sofá'] },
  { icon: 'mdi:bed', keywords: ['bedroom', 'dormitorio', 'habitacion', 'habitación', 'chambre', 'schlafzimmer', 'camera da letto', 'cuarto', 'bed', 'cama'] },
  { icon: 'mdi:bed-single', keywords: ['guest', 'invitados', 'kids', 'niños', 'infantil', 'kinderzimmer'] },
  { icon: 'mdi:countertop', keywords: ['kitchen', 'cocina', 'cuisine', 'kuche', 'küche', 'cucina', 'cozinha'] },
  { icon: 'mdi:fridge', keywords: ['fridge', 'nevera', 'frigorifico', 'frigorífico', 'refrigerator', 'kuhlschrank', 'kühlschrank', 'freezer', 'congelador'] },
  { icon: 'mdi:silverware-fork-knife', keywords: ['dining', 'comedor', 'salle a manger', 'esszimmer', 'pantry', 'despensa'] },
  { icon: 'mdi:shower', keywords: ['bathroom', 'baño', 'bano', 'aseo', 'salle de bain', 'badezimmer', 'bagno', 'shower', 'ducha'] },
  { icon: 'mdi:toilet', keywords: ['toilet', 'wc', 'lavabo', 'servicio'] },
  { icon: 'mdi:garage', keywords: ['garage', 'garaje', 'cochera', 'carport'] },
  { icon: 'mdi:car', keywords: ['car', 'coche', 'auto', 'vehiculo', 'vehículo', 'voiture'] },
  { icon: 'mdi:tools', keywords: ['tools', 'workshop', 'taller', 'herramientas', 'atelier', 'werkstatt', 'bricolaje'] },
  { icon: 'mdi:desk', keywords: ['office', 'oficina', 'despacho', 'estudio', 'bureau', 'buro', 'büro', 'arbeitszimmer', 'desk', 'escritorio'] },
  { icon: 'mdi:bookshelf', keywords: ['library', 'biblioteca', 'books', 'libros', 'bibliotheque', 'bibliothek', 'shelf', 'estanteria', 'estantería'] },
  { icon: 'mdi:wardrobe', keywords: ['wardrobe', 'closet', 'armario', 'ropero', 'vestidor', 'placard', 'kleiderschrank'] },
  { icon: 'mdi:hanger', keywords: ['clothes', 'ropa', 'vetements', 'kleidung', 'dressing'] },
  { icon: 'mdi:washing-machine', keywords: ['laundry', 'lavadero', 'lavanderia', 'lavandería', 'buanderie', 'waschkuche', 'waschküche', 'washing'] },
  { icon: 'mdi:stairs', keywords: ['stairs', 'escalera', 'escaleras', 'escalier', 'treppe', 'hall', 'pasillo', 'recibidor', 'entrada', 'entrance'] },
  { icon: 'mdi:home-roof', keywords: ['attic', 'atico', 'ático', 'desvan', 'desván', 'buhardilla', 'grenier', 'dachboden', 'soffitta'] },
  { icon: 'mdi:home-floor-negative-1', keywords: ['basement', 'sotano', 'sótano', 'cellar', 'cave', 'keller', 'cantina', 'bodega'] },
  { icon: 'mdi:warehouse', keywords: ['storage', 'trastero', 'almacen', 'almacén', 'deposito', 'depósito', 'warehouse', 'lager', 'cuarto de herramientas'] },
  { icon: 'mdi:package-variant-closed', keywords: ['box', 'caja', 'boite', 'boîte', 'karton', 'kiste', 'scatola', 'package', 'paquete'] },
  { icon: 'mdi:archive', keywords: ['archive', 'archivo', 'archives', 'archiv', 'documents', 'documentos'] },
  { icon: 'mdi:tree', keywords: ['garden', 'jardin', 'jardín', 'garten', 'giardino', 'yard', 'patio', 'huerto'] },
  { icon: 'mdi:flower', keywords: ['terrace', 'terraza', 'balcony', 'balcon', 'balcón', 'balkon', 'terrasse', 'porch', 'porche'] },
  { icon: 'mdi:pool', keywords: ['pool', 'piscina', 'piscine', 'schwimmbad'] },
  { icon: 'mdi:shed', keywords: ['shed', 'caseta', 'cobertizo', 'abri', 'schuppen'] },
  { icon: 'mdi:television', keywords: ['tv', 'television', 'televisión', 'media', 'cine', 'cinema', 'home cinema'] },
  { icon: 'mdi:gamepad-variant', keywords: ['games', 'juegos', 'gaming', 'jeux', 'spiele', 'playroom', 'sala de juegos'] },
  { icon: 'mdi:dumbbell', keywords: ['gym', 'gimnasio', 'fitness', 'sport', 'deporte'] },
  { icon: 'mdi:baby-carriage', keywords: ['nursery', 'bebe', 'bebé', 'baby', 'kinder'] },
  { icon: 'mdi:dog', keywords: ['pet', 'mascota', 'perro', 'dog', 'chien', 'hund', 'gato', 'cat'] },
  { icon: 'mdi:server', keywords: ['server', 'servidor', 'rack', 'network', 'red', 'it', 'datacenter'] },
  { icon: 'mdi:laptop', keywords: ['computer', 'ordenador', 'computadora', 'ordinateur', 'electronics', 'electronica', 'electrónica'] },
  { icon: 'mdi:music', keywords: ['music', 'musica', 'música', 'musique', 'musik', 'studio'] },
  { icon: 'mdi:palette', keywords: ['art', 'arte', 'craft', 'manualidades', 'hobby', 'atelier'] },
  { icon: 'mdi:needle', keywords: ['sewing', 'costura', 'couture', 'nahen', 'nähen'] },
  { icon: 'mdi:wine', keywords: ['wine', 'vino', 'vin', 'wein', 'vinoteca', 'bar'] },
  { icon: 'mdi:medical-bag', keywords: ['medicine', 'botiquin', 'botiquín', 'pharmacy', 'farmacia', 'first aid', 'medicamentos'] },
  { icon: 'mdi:broom', keywords: ['cleaning', 'limpieza', 'menage', 'ménage', 'putzen'] },
  { icon: 'mdi:lightbulb', keywords: ['lights', 'luces', 'lampara', 'lámpara', 'lamp', 'electricidad'] },
  { icon: 'mdi:water-boiler', keywords: ['boiler', 'caldera', 'calefaccion', 'calefacción', 'heating', 'chaudiere', 'heizung'] },
  { icon: 'mdi:door', keywords: ['door', 'puerta', 'porte', 'tur', 'tür'] },
  { icon: 'mdi:dresser', keywords: ['drawer', 'cajon', 'cajón', 'tiroir', 'schublade', 'cajonera', 'chest'] },
  { icon: 'mdi:cupboard', keywords: ['cupboard', 'cabinet', 'alacena', 'mueble', 'aparador', 'placard', 'schrank'] },
  { icon: 'mdi:safe', keywords: ['safe', 'caja fuerte', 'coffre', 'tresor'] },
  { icon: 'mdi:briefcase', keywords: ['work', 'trabajo', 'travail', 'arbeit', 'business', 'empresa'] },
  { icon: 'mdi:office-building', keywords: ['building', 'edificio', 'immeuble', 'gebaude', 'gebäude', 'company', 'store', 'tienda', 'local'] },
  { icon: 'mdi:caravan', keywords: ['caravan', 'caravana', 'autocaravana', 'camper', 'rv'] },
  { icon: 'mdi:sail-boat', keywords: ['boat', 'barco', 'bateau', 'boot', 'velero'] },
  { icon: 'mdi:bicycle', keywords: ['bike', 'bicicleta', 'velo', 'vélo', 'fahrrad'] },
  { icon: 'mdi:tent', keywords: ['camping', 'tienda de campaña', 'tent', 'zelt'] },
  { icon: 'mdi:school', keywords: ['school', 'colegio', 'escuela', 'ecole', 'école', 'schule'] },
  { icon: 'mdi:map-marker', keywords: ['location', 'ubicacion', 'ubicación', 'lugar', 'place', 'lieu', 'ort'] },
]

export const DEFAULT_LOCATION_ICON = 'mdi:map-marker'

/**
 * Icono sugerido para un nombre de ubicación: la palabra clave más larga
 * contenida en el nombre (sin acentos ni mayúsculas) gana, para que
 * "Cuarto de herramientas" prefiera `warehouse` a `bed`.
 */
export function matchLocationIcon(name: string): string | null {
  const n = ` ${fold(name).replace(/[^\p{L}\p{N}]+/gu, ' ')} `
  let best: { icon: string, len: number } | null = null
  for (const def of LOCATION_ICONS) {
    for (const kw of def.keywords) {
      const k = fold(kw)
      if (k.length < 2) continue
      // Coincidencia por palabra (o prefijo de palabra) para evitar falsos
      // positivos como "bar" dentro de "barco".
      if (n.includes(` ${k} `) || n.includes(` ${k}s `) || n.includes(` ${k}es `)) {
        if (!best || k.length > best.len) best = { icon: def.icon, len: k.length }
      }
    }
  }
  return best?.icon ?? null
}

/** Busca iconos del catálogo por texto (selector). */
export function searchCatalog(text: string): LocationIconDef[] {
  const q = fold(text)
  if (q === '') return [...LOCATION_ICONS]
  return LOCATION_ICONS.filter(d => d.icon.includes(q) || d.keywords.some(k => fold(k).includes(q)))
}

export type IconKind = { kind: 'none' } | { kind: 'iconify', prefix: string, name: string } | { kind: 'custom', file: string }

const ICONIFY = /^([a-z0-9]+(?:-[a-z0-9]+)*):([a-z0-9]+(?:[-_][a-z0-9]+)*)$/
const CUSTOM = /^custom:([a-f0-9]{64}\.(?:svg|png|jpg|webp|gif))$/

/** Interpreta una `IconRef` (vo.IconRef en el backend). */
export function parseIconRef(ref: string | null | undefined): IconKind {
  const s = (ref ?? '').trim()
  const c = CUSTOM.exec(s)
  if (c) return { kind: 'custom', file: c[1]! }
  const m = ICONIFY.exec(s)
  if (m) return { kind: 'iconify', prefix: m[1]!, name: m[2]! }
  return { kind: 'none' }
}
