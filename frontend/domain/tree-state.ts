import type { TreeNode } from './models'

/**
 * Estado del árbol de /locations en la URL (sección 5.2): cada nodo
 * expandido se representa con los 8 primeros caracteres de su UUID, unidos
 * por puntos en el fragmento (`/locations#a1b2c3d4.e5f6a7b8`). Así el enlace
 * es corto, compartible y no revela los identificadores completos.
 */
export const NODE_HASH_LENGTH = 8
const MAX_EXPANDED = 200

export function nodeHash(id: string): string {
  return id.replace(/-/g, '').slice(0, NODE_HASH_LENGTH).toLowerCase()
}

export function encodeExpanded(ids: Iterable<string>): string {
  const hashes = [...new Set([...ids].map(nodeHash))].sort()
  return hashes.slice(0, MAX_EXPANDED).join('.')
}

/** Ids de nodos del árbol cuyo hash aparece en el fragmento. */
export function decodeExpanded(hash: string, tree: readonly TreeNode[]): Set<string> {
  const wanted = new Set(
    hash.replace(/^#/, '').split('.').map(s => s.trim().toLowerCase())
      .filter(s => /^[0-9a-f]{8}$/.test(s)).slice(0, MAX_EXPANDED),
  )
  const out = new Set<string>()
  if (wanted.size === 0) return out
  const walk = (nodes: readonly TreeNode[]) => {
    for (const n of nodes) {
      if (wanted.has(nodeHash(n.id))) out.add(n.id)
      walk(n.children)
    }
  }
  walk(tree)
  return out
}

/** Ids de todos los nodos con hijos (para "expandir todo"). */
export function expandableIds(tree: readonly TreeNode[]): string[] {
  const out: string[] = []
  const walk = (nodes: readonly TreeNode[]) => {
    for (const n of nodes) {
      if (n.children.length > 0) out.push(n.id)
      walk(n.children)
    }
  }
  walk(tree)
  return out
}

/** Filtra el árbol a los nodos cuyo nombre (o el de un descendiente) coincide. */
export function filterTree(tree: readonly TreeNode[], text: string): TreeNode[] {
  const q = fold(text)
  if (q === '') return [...tree]
  const out: TreeNode[] = []
  for (const n of tree) {
    const children = filterTree(n.children, text)
    if (fold(n.name).includes(q) || children.length > 0) out.push({ ...n, children })
  }
  return out
}

/** Minúsculas sin diacríticos (equivalente cliente de `bh_fold`). */
export function fold(s: string): string {
  return s.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase().trim()
}
