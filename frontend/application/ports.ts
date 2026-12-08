import type { Collection, EntityType, Tag, TreeNode } from '../domain/models'

/**
 * Puertos de salida de la capa de aplicación. adapters/ los implementa
 * (HTTP, WebSocket, localStorage) y el composition root
 * (adapters/plugins/01.composition.ts) los registra con `providePorts`.
 * Así los stores y composables se prueban con dobles en memoria.
 */

/** Temas de eventos del hub WebSocket (out.Topic en el backend). */
export const SERVER_TOPICS = [
  'entity.mutation',
  'tag.mutation',
  'location.mutation',
  'user.mutation',
  'export.mutation',
  'import.mutation',
  'group.mutation',
] as const
export type ServerTopic = (typeof SERVER_TOPICS)[number]

export interface TaxonomyGateway {
  listTags(): Promise<Tag[]>
  listEntityTypes(): Promise<EntityType[]>
  entityTree(withItems: boolean): Promise<TreeNode[]>
}

/** Colecciones del usuario (GET /v1/groups/all, sin X-Tenant). */
export interface CollectionsGateway {
  list(): Promise<Collection[]>
}

/** Preferencias del usuario en /v1/users/self/settings. */
export interface SettingsGateway {
  load(): Promise<unknown>
  save(settings: Record<string, unknown>): Promise<void>
}

/** Almacenamiento clave-valor del dispositivo (localStorage). */
export interface KeyValueStorage {
  get(key: string): string | null
  set(key: string, value: string): void
  remove(key: string): void
  /** Avisa cuando otra pestaña cambia la clave. Devuelve la baja. */
  watch?(key: string, onChange: (value: string | null) => void): () => void
}

/** Suscripción a eventos en tiempo real. Devuelve la función de baja. */
export interface ServerEvents {
  on(topic: ServerTopic, handler: () => void): () => void
}

export interface Ports {
  taxonomy: TaxonomyGateway
  collections: CollectionsGateway
  settings: SettingsGateway
  storage: KeyValueStorage
  events: ServerEvents
}
