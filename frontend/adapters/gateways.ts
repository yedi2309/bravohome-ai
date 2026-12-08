import type { CollectionsGateway, SettingsGateway, TaxonomyGateway } from '../application/ports'
import type { EntityType, Tag, TreeNode } from '../domain/models'
import type { EntityTypeResponse, TagResponse, TreeNodeResponse } from './api/types/data-contracts'
import type { UserClient } from './api/user-client'

/**
 * Implementaciones HTTP de los puertos de aplicación. Traducen los contratos
 * generados a los modelos de dominio: es la única capa que conoce ambos.
 */
export function toTag(t: TagResponse): Tag {
  return {
    id: t.id, parentId: t.parentId, name: t.name, description: t.description,
    color: t.color, icon: t.icon, entityCount: t.entityCount,
  }
}

export function toEntityType(t: EntityTypeResponse): EntityType {
  return {
    id: t.id, name: t.name, description: t.description, icon: t.icon,
    isLocation: t.isLocation, defaultTemplateId: t.defaultTemplateId,
  }
}

export function toTreeNode(n: TreeNodeResponse): TreeNode {
  return { id: n.id, name: n.name, icon: n.icon, isLocation: n.isLocation, children: (n.children ?? []).map(toTreeNode) }
}

export function createTaxonomyGateway(client: UserClient): TaxonomyGateway {
  return {
    listTags: async () => (await client.tags.list()).map(toTag),
    listEntityTypes: async () => (await client.entityTypes.list()).map(toEntityType),
    entityTree: async withItems => (await client.items.tree(withItems)).map(toTreeNode),
  }
}

export function createSettingsGateway(client: UserClient): SettingsGateway {
  return {
    load: () => client.user.settings(),
    save: settings => client.user.saveSettings(settings),
  }
}

export function createCollectionsGateway(client: UserClient): CollectionsGateway {
  return {
    list: async () => (await client.group.all()).map(g => ({ id: g.id, name: g.name, currency: g.currency, role: g.role })),
  }
}
