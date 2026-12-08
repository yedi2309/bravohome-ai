import type { Collection, EntityType, Tag, TreeNode } from '../../domain/models'
import type { CollectionsGateway, KeyValueStorage, Ports, ServerEvents, ServerTopic, SettingsGateway, TaxonomyGateway } from '../ports'

/** Dobles en memoria de los puertos para los tests de application/. */
export class FakeEvents implements ServerEvents {
  private readonly handlers = new Map<ServerTopic, Set<() => void>>()

  on(topic: ServerTopic, handler: () => void) {
    const set = this.handlers.get(topic) ?? new Set()
    set.add(handler)
    this.handlers.set(topic, set)
    return () => set.delete(handler)
  }

  emit(topic: ServerTopic) {
    for (const h of this.handlers.get(topic) ?? []) h()
  }

  count(topic: ServerTopic) {
    return this.handlers.get(topic)?.size ?? 0
  }
}

export class FakeStorage implements KeyValueStorage {
  readonly data = new Map<string, string>()
  private readonly watchers = new Map<string, Set<(v: string | null) => void>>()

  get(key: string) {
    return this.data.get(key) ?? null
  }

  set(key: string, value: string) {
    this.data.set(key, value)
  }

  remove(key: string) {
    this.data.delete(key)
  }

  watch(key: string, onChange: (v: string | null) => void) {
    const set = this.watchers.get(key) ?? new Set()
    set.add(onChange)
    this.watchers.set(key, set)
    return () => set.delete(onChange)
  }

  /** Simula que otra pestaña escribe la clave. */
  externalWrite(key: string, value: string) {
    this.data.set(key, value)
    for (const w of this.watchers.get(key) ?? []) w(value)
  }
}

export class FakeSettings implements SettingsGateway {
  remote: Record<string, unknown> = {}
  saves: Record<string, unknown>[] = []
  loads = 0
  failSaves = 0
  /** Si se fija, load() espera a esta promesa (para simular solapes). */
  gate: Promise<void> | null = null

  async load() {
    this.loads++
    const snapshot = structuredClone(this.remote)
    if (this.gate) await this.gate
    return snapshot
  }

  async save(settings: Record<string, unknown>) {
    if (this.failSaves > 0) {
      this.failSaves--
      throw new Error('network')
    }
    this.saves.push(structuredClone(settings))
    this.remote = structuredClone(settings)
  }
}

export class FakeTaxonomy implements TaxonomyGateway {
  tags: Tag[] = []
  types: EntityType[] = []
  tree: TreeNode[] = []
  calls = { tags: 0, types: 0, tree: 0 }

  async listTags() {
    this.calls.tags++
    return [...this.tags]
  }

  async listEntityTypes() {
    this.calls.types++
    return [...this.types]
  }

  async entityTree() {
    this.calls.tree++
    return [...this.tree]
  }
}

export class FakeCollections implements CollectionsGateway {
  list_: Collection[] = []
  calls = 0

  async list() {
    this.calls++
    return [...this.list_]
  }
}

export function fakePorts(): Ports & { taxonomy: FakeTaxonomy, collections: FakeCollections, settings: FakeSettings, storage: FakeStorage, events: FakeEvents } {
  return { taxonomy: new FakeTaxonomy(), collections: new FakeCollections(), settings: new FakeSettings(), storage: new FakeStorage(), events: new FakeEvents() }
}
