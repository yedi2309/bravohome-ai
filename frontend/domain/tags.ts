import { invalid, valid, type Validation } from './result'

/**
 * Jerarquía de etiquetas, réplica de `taxonomy.CheckPlacement` y
 * `taxonomy.Ancestors`: profundidad máxima 5 (una raíz tiene profundidad 1) y
 * sin ciclos. La UI lo usa para deshabilitar padres inválidos en el selector.
 */
export const MAX_TAG_DEPTH = 5

export interface TagNode {
  readonly id: string
  readonly parentId: string | null
}

export type ParentMap = ReadonlyMap<string, string | null>

export function parentMap(tags: readonly TagNode[]): Map<string, string | null> {
  return new Map(tags.map(t => [t.id, t.parentId]))
}

/** Ancestros de `id`, padre primero. Se detiene ante un ciclo. */
export function ancestors(id: string, parents: ParentMap): string[] {
  const out: string[] = []
  const seen = new Set([id])
  let cur = parents.get(id) ?? null
  while (cur !== null && !seen.has(cur)) {
    out.push(cur)
    seen.add(cur)
    cur = parents.get(cur) ?? null
  }
  return out
}

/** Altura del subárbol de `id` (1 si no tiene hijas). */
export function subtreeHeight(id: string, parents: ParentMap): number {
  const children = new Map<string, string[]>()
  for (const [child, parent] of parents) {
    if (parent === null) continue
    const list = children.get(parent) ?? []
    list.push(child)
    children.set(parent, list)
  }
  const height = (node: string, seen: Set<string>): number => {
    if (seen.has(node)) return 0
    seen.add(node)
    let h = 0
    for (const c of children.get(node) ?? []) h = Math.max(h, height(c, seen))
    return h + 1
  }
  return height(id, new Set())
}

/**
 * Valida colocar la etiqueta `self` bajo `parentId` (`null` = raíz). Para una
 * etiqueta nueva `self` es `null`.
 */
export function checkPlacement(self: string | null, parentId: string | null, parents: ParentMap): Validation {
  if (parentId === null) return valid
  if (self !== null && parentId === self) return invalid('parentId', 'a tag cannot be its own parent')
  const ancestry = [parentId, ...ancestors(parentId, parents)]
  if (self !== null && ancestry.includes(self)) return invalid('parentId', 'would create a cycle')
  const height = self === null ? 1 : Math.max(subtreeHeight(self, parents), 1)
  if (ancestry.length + height > MAX_TAG_DEPTH) {
    return invalid('parentId', 'tag hierarchy cannot be deeper than 5 levels')
  }
  return valid
}

/** Ids de las etiquetas que pueden ser padre de `self`. */
export function validParents(self: string | null, parents: ParentMap): string[] {
  return [...parents.keys()].filter(id => checkPlacement(self, id, parents).ok)
}

/** Las etiquetas indicadas más todos sus ancestros, sin duplicados. */
export function withAncestors(ids: Iterable<string>, parents: ParentMap): string[] {
  const out = new Set<string>()
  for (const id of ids) {
    out.add(id)
    for (const a of ancestors(id, parents)) out.add(a)
  }
  return [...out]
}

const HEX_COLOR = /^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/i

export function validateTagColor(color: string): Validation {
  return color === '' || HEX_COLOR.test(color) ? valid : invalid('color', 'must be a hex color like #1B365D')
}
