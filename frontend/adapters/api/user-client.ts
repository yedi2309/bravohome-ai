import { BackupsAPI, GroupAPI, StatsAPI } from './classes/group'
import { ItemsAPI } from './classes/items'
import { LabelTemplatesAPI } from './classes/labels'
import { MaintenanceAPI } from './classes/maintenance'
import { EntityTypesAPI, TagsAPI, TemplatesAPI } from './classes/taxonomy'
import { ActionsAPI, AssetsAPI, LocationIconsAPI, NotifiersAPI, ProductsAPI, ReportsAPI } from './classes/tools'
import { UserAPI } from './classes/user'
import type { HttpClient } from './http-client'

/** Las 16 clases cliente que expone `useUserApi()` (sección 5.3). */
export interface UserClient {
  readonly http: HttpClient
  readonly tags: TagsAPI
  readonly items: ItemsAPI
  readonly templates: TemplatesAPI
  readonly entityTypes: EntityTypesAPI
  readonly labelTemplates: LabelTemplatesAPI
  readonly maintenance: MaintenanceAPI
  readonly group: GroupAPI
  readonly user: UserAPI
  readonly actions: ActionsAPI
  readonly stats: StatsAPI
  readonly assets: AssetsAPI
  readonly reports: ReportsAPI
  readonly notifiers: NotifiersAPI
  readonly products: ProductsAPI
  readonly locationIcons: LocationIconsAPI
  readonly backups: BackupsAPI
}

export function createUserClient(http: HttpClient): UserClient {
  return {
    http,
    tags: new TagsAPI(http),
    items: new ItemsAPI(http),
    templates: new TemplatesAPI(http),
    entityTypes: new EntityTypesAPI(http),
    labelTemplates: new LabelTemplatesAPI(http),
    maintenance: new MaintenanceAPI(http),
    group: new GroupAPI(http),
    user: new UserAPI(http),
    actions: new ActionsAPI(http),
    stats: new StatsAPI(http),
    assets: new AssetsAPI(http),
    reports: new ReportsAPI(http),
    notifiers: new NotifiersAPI(http),
    products: new ProductsAPI(http),
    locationIcons: new LocationIconsAPI(http),
    backups: new BackupsAPI(http),
  }
}
