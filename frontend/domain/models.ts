/**
 * Modelos de lectura que usan los stores y la UI. Son independientes de los
 * contratos HTTP generados (`adapters/api/types/data-contracts.ts`): los
 * gateways de adapters/ traducen un formato al otro, de modo que un cambio en
 * la API no se propaga más allá de esa capa.
 */
export interface Tag {
  readonly id: string
  readonly parentId: string | null
  readonly name: string
  readonly description: string
  readonly color: string
  readonly icon: string
  readonly entityCount: number
}

export interface EntityType {
  readonly id: string
  readonly name: string
  readonly description: string
  readonly icon: string
  readonly isLocation: boolean
  readonly defaultTemplateId: string | null
}

/** Nodo del árbol de entidades (GET /v1/entities/tree). */
export interface TreeNode {
  readonly id: string
  readonly name: string
  readonly icon: string
  readonly isLocation: boolean
  readonly children: readonly TreeNode[]
}

/** Ubicación aplanada con su ruta (para selectores y breadcrumbs). */
export interface LocationOption {
  readonly id: string
  readonly name: string
  readonly icon: string
  readonly depth: number
  /** Nombres de los ancestros, raíz primero, incluida la propia ubicación. */
  readonly path: readonly string[]
}

/**
 * Aplana el árbol a las ubicaciones en orden de recorrido (preorden). Los
 * artículos se omiten, pero se recorren sus hijos: una ubicación puede
 * colgar de un artículo contenedor.
 */
export function flattenLocations(nodes: readonly TreeNode[]): LocationOption[] {
  const out: LocationOption[] = []
  const walk = (list: readonly TreeNode[], path: readonly string[], depth: number) => {
    for (const n of list) {
      const p = [...path, n.name]
      if (n.isLocation) out.push({ id: n.id, name: n.name, icon: n.icon, depth, path: p })
      walk(n.children, p, n.isLocation ? depth + 1 : depth)
    }
  }
  walk(nodes, [], 0)
  return out
}

/** Colección (grupo) a la que pertenece el usuario. */
export interface Collection {
  readonly id: string
  readonly name: string
  readonly currency: string
  /** Rol del usuario en la colección: "owner" o "member". */
  readonly role: string
}

/**
 * Colección activa: la elegida si sigue siendo accesible; si no, la
 * predeterminada del usuario; si no, la primera. `null` si no tiene ninguna
 * (la SPA lleva entonces a /no-collections).
 */
export function pickCollection(current: string | null, defaultId: string | null, list: readonly Collection[]): string | null {
  const ids = new Set(list.map(c => c.id))
  if (current !== null && ids.has(current)) return current
  if (defaultId !== null && ids.has(defaultId)) return defaultId
  return list[0]?.id ?? null
}
