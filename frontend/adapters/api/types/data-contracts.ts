/* eslint-disable */
// Código generado por backend/cmd/tools/typegen a partir de docs/api/openapi.json.
// NO EDITAR A MANO: regenerar con "task generate" (AGENT.md, regla 8).

export interface AILookupRequest {
  currency?: string;
  existingTags?: string[];
  language?: string;
  prompt: string;
}

export interface AIProviderStatusResponse {
  configured: boolean;
  id: string;
  /** KeyHint son los últimos 4 caracteres de la clave guardada. */
  keyHint: string;
  model: string;
}

export interface AISettingsResponse {
  /**
   * Provider es el proveedor activo: "", "gemini", "anthropic" u "openai".
   * Vacío = la IA configurada en el servidor.
   */
  provider: string;
  providers: AIProviderStatusResponse[];
  vision: AIProviderStatusResponse;
}

export interface APIKeyCreatedResponse {
  createdAt: string;
  expiresAt: string | null;
  id: string;
  lastUsedAt: string | null;
  name: string;
  token: string;
}

export interface APIKeyRequest {
  expiresAt?: string | null;
  name: string;
}

export interface APIKeyResponse {
  createdAt: string;
  expiresAt: string | null;
  id: string;
  lastUsedAt: string | null;
  name: string;
}

export interface APISummary {
  allowRegistration: boolean;
  build: BuildInfo;
  demo: boolean;
  labelPrinting: boolean;
  latest: LatestVersion;
  oidc: OIDCStatus;
  telemetry: Telemetry;
  title: string;
}

export interface ActionResultResponse {
  completed: number;
}

export interface AttachmentResponse {
  id: string;
  mimeType: string;
  primary: boolean;
  thumbnailId: string | null;
  title: string;
  type: AttachmentType;
}

export type AttachmentType = "photo" | "manual" | "warranty" | "attachment" | "receipt" | "thumbnail";

export interface AttachmentUpdateRequest {
  primary?: boolean;
  title?: string;
  type: string;
}

export interface BarcodeProductResponse {
  barcode: string;
  description: string;
  imageBase64?: string;
  manufacturer: string;
  modelNumber: string;
  name: string;
  searchEngine: string;
}

export interface BuildInfo {
  buildTime: string;
  commit: string;
  version: string;
}

export interface ChangePasswordRequest {
  current: string;
  new: string;
}

export interface CreateFromTemplateRequest {
  entityTypeId?: string | null;
  name?: string;
  parentId?: string | null;
}

export interface Currency {
  code: string;
  decimals: number;
  name: string;
  symbol: string;
}

export interface DuplicateRequest {
  copyAttachments?: boolean;
  copyCustomFields?: boolean;
  copyMaintenance?: boolean;
  copyPrefix?: string;
}

export interface EntityCreateRequest {
  description?: string;
  entityTypeId?: string;
  icon?: string;
  locationId?: string | null;
  manufacturer?: string;
  modelNumber?: string;
  name: string;
  parentId?: string | null;
  purchaseFrom?: string;
  purchasePrice?: number;
  quantity?: number | null;
  tagIds?: string[];
}

export interface EntityListResponse {
  items: EntitySummaryResponse[];
  page: number;
  pageSize: number;
  total: number;
  totalPrice: number;
}

export interface EntityPatchRequest {
  archived?: boolean | null;
  locationId?: string | null;
  parentId?: string | null;
  quantity?: number | null;
  tagIds?: string[] | null;
}

export interface EntityResponse {
  archived: boolean;
  assetId: string;
  attachments: AttachmentResponse[];
  createdAt: string;
  description: string;
  effectiveLocationId: string | null;
  entityTypeId: string;
  fields: FieldResponse[];
  icon: string;
  id: string;
  imageId: string | null;
  importRef: string;
  insured: boolean;
  isLocation: boolean;
  lifetimeWarranty: boolean;
  locationId: string | null;
  manufacturer: string;
  modelNumber: string;
  name: string;
  notes: string;
  parentId: string | null;
  purchaseDate: string;
  purchaseFrom: string;
  purchasePrice: number;
  quantity: number;
  serialNumber: string;
  soldDate: string;
  soldNotes: string;
  soldPrice: number;
  soldTo: string;
  syncChildEntityLocations: boolean;
  tagIds: string[];
  thumbnailId: string | null;
  updatedAt: string;
  warrantyDetails: string;
  warrantyExpires: string;
}

export interface EntitySummaryResponse {
  archived: boolean;
  assetId: string;
  createdAt: string;
  description: string;
  effectiveLocationId: string | null;
  entityTypeId: string;
  icon: string;
  id: string;
  imageId: string | null;
  insured: boolean;
  isLocation: boolean;
  locationId: string | null;
  name: string;
  parentId: string | null;
  purchasePrice: number;
  quantity: number;
  tagIds: string[];
  thumbnailId: string | null;
  updatedAt: string;
}

export interface EntityTypeRequest {
  defaultTemplateId?: string | null;
  description?: string;
  icon?: string;
  isLocation?: boolean;
  name: string;
}

export interface EntityTypeResponse {
  defaultTemplateId: string | null;
  description: string;
  icon: string;
  id: string;
  isLocation: boolean;
  name: string;
}

export interface EntityUpdateRequest {
  archived?: boolean;
  assetId?: string;
  description?: string;
  entityTypeId?: string;
  fields?: FieldRequest[];
  icon?: string;
  importRef?: string;
  insured?: boolean;
  lifetimeWarranty?: boolean;
  locationId?: string | null;
  manufacturer?: string;
  modelNumber?: string;
  name: string;
  notes?: string;
  parentId?: string | null;
  purchaseDate?: string;
  purchaseFrom?: string;
  purchasePrice?: number;
  quantity?: number;
  serialNumber?: string;
  soldDate?: string;
  soldNotes?: string;
  soldPrice?: number;
  soldTo?: string;
  syncChildEntityLocations?: boolean;
  tagIds?: string[];
  warrantyDetails?: string;
  warrantyExpires?: string;
}

export interface ErrorBody {
  error: string;
  fields?: Record<string, string>;
}

export interface ExportResponse {
  createdAt: string;
  error?: string;
  id: string;
  kind: string;
  progress: number;
  sizeBytes: number;
  status: string;
  updatedAt: string;
}

export interface ExternalAttachmentRequest {
  title?: string;
  url: string;
}

export interface FieldRequest {
  booleanValue?: boolean;
  description?: string;
  id?: string | null;
  name: string;
  numberValue?: number;
  textValue?: string;
  timeValue?: string | null;
  type: "text" | "number" | "boolean" | "time";
}

export interface FieldResponse {
  booleanValue: boolean;
  description: string;
  id: string;
  name: string;
  numberValue: number;
  textValue: string;
  timeValue: string | null;
  type: string;
}

export interface FieldValuesResponse {
  field: string;
  values: string[];
}

export interface ForgotPasswordRequest {
  email: string;
}

export interface GroupRequest {
  currency?: string;
  name: string;
}

export interface GroupResponse {
  createdAt: string;
  currency: string;
  id: string;
  name: string;
  role: string;
}

export interface GroupStatisticsResponse {
  totalItemPrice: number;
  totalItems: number;
  totalLocations: number;
  totalTags: number;
  totalUsers: number;
  totalWithWarranty: number;
}

export interface ImageCandidateResponse {
  imageBase64: string;
  license?: string;
  provider: string;
  source: string;
  title: string;
}

export interface ImageSearchRequest {
  language?: string;
  query: string;
}

export interface ImportResultResponse {
  created: number;
  updated: number;
}

export interface InvitationCreatedResponse {
  expiresAt: string;
  id: string;
  token: string;
  uses: number;
}

export interface InvitationRequest {
  expiresAt?: string;
  uses?: number;
}

export interface InvitationResponse {
  expiresAt: string;
  id: string;
  uses: number;
}

export interface LabelPresetResponse {
  brand: string;
  height: number;
  id: string;
  name: string;
  sheet: SheetLayoutBody | null;
  width: number;
}

export interface LabelTemplateRequest {
  canvasData?: Record<string, unknown>;
  description?: string;
  dpi?: number;
  height?: number;
  isShared?: boolean;
  name: string;
  offsetX?: number;
  offsetY?: number;
  outputFormat: "png" | "pdf";
  preset?: string;
  sheetLayout?: SheetLayoutBody | null;
  width?: number;
}

export interface LabelTemplateResponse {
  canvasData: Record<string, unknown>;
  description: string;
  dpi: number;
  height: number;
  id: string;
  isShared: boolean;
  name: string;
  offsetX: number;
  offsetY: number;
  outputFormat: string;
  ownerId: string;
  preset: string;
  sheetLayout: SheetLayoutBody | null;
  width: number;
}

export interface LatestVersion {
  date: string;
  version: string;
}

export interface LocationIconRequest {
  data?: string;
  iconify?: string;
}

export interface LocationIconResponse {
  icon: string;
}

export interface LoginRequest {
  password: string;
  stayLoggedIn?: boolean;
  username: string;
}

export interface MaintenanceRequest {
  completedDate?: string;
  cost?: number;
  description?: string;
  name: string;
  scheduledDate?: string;
}

export interface MaintenanceResponse {
  completedDate: string;
  cost: number;
  description: string;
  entityId: string;
  entityName: string;
  id: string;
  name: string;
  scheduledDate: string;
  status: string;
}

export interface MemberResponse {
  email: string;
  name: string;
  role: string;
  userId: string;
}

export interface NotifierRequest {
  isActive?: boolean | null;
  name: string;
  url: string;
}

export interface NotifierResponse {
  id: string;
  isActive: boolean;
  name: string;
  url: string;
}

export interface NotifierTestRequest {
  url: string;
}

export interface NotifierUpdateRequest {
  isActive?: boolean;
  name: string;
  url?: string;
}

export interface OIDCStatus {
  allowLocal: boolean;
  autoRedirect: boolean;
  buttonText: string;
  enabled: boolean;
}

export interface OrganizerTotalResponse {
  /** Count es el número de artículos que suman Total. */
  count: number;
  id: string;
  name: string;
  total: number;
}

export interface PathItemResponse {
  id: string;
  isLocation: boolean;
  name: string;
}

export interface PictureLookupRequest {
  currency?: string;
  existingTags?: string[];
  image: string;
  language?: string;
}

export interface PrintItem {
  copies?: number;
  entityId?: string;
}

export interface PrintRequest {
  items: PrintItem[];
}

export interface ProductSuggestionResponse {
  currency?: string;
  description: string;
  imageBase64?: string;
  imageSource?: string;
  manufacturer: string;
  modelNumber: string;
  name: string;
  purchaseFrom: string;
  purchasePrice: number | null;
  purchaseUrl?: string;
  sources: string[];
  tags: string[];
  vision?: VisionResponse | null;
  warning?: string;
}

export interface RegisterRequest {
  email: string;
  name: string;
  password: string;
  token?: string;
}

export interface RenderAssetsRequest {
  format: "png" | "pdf";
  from?: string;
  pageSize?: "Letter" | "A4" | "Custom";
  showCutGuide?: boolean;
  skipLabels?: number;
  to?: string;
}

export interface RenderRequest {
  entityIds?: string[];
  format: "png" | "pdf";
  pageSize?: "Letter" | "A4" | "Custom";
  showCutGuide?: boolean;
  skipLabels?: number;
}

export interface ResetPasswordRequest {
  password: string;
  token: string;
}

export interface SheetLayoutBody {
  columns?: number;
  gutterX?: number;
  gutterY?: number;
  marginLeft?: number;
  marginTop?: number;
  pageHeight?: number;
  pageSize: "Letter" | "A4" | "Custom";
  pageWidth?: number;
  rows?: number;
  showCutGuide?: boolean;
}

export interface TagRequest {
  color?: string;
  description?: string;
  icon?: string;
  name: string;
  parentId?: string | null;
}

export interface TagResponse {
  color: string;
  description: string;
  entityCount: number;
  icon: string;
  id: string;
  name: string;
  parentId: string | null;
}

export interface Telemetry {
  enabled: boolean;
}

export interface TemplateRequest {
  defaultDescription?: string;
  defaultInsured?: boolean;
  defaultLifetimeWarranty?: boolean;
  defaultLocationId?: string | null;
  defaultManufacturer?: string;
  defaultModelNumber?: string;
  defaultName?: string;
  defaultQuantity?: number | null;
  defaultTagIds?: string[];
  defaultWarrantyDetails?: string;
  description?: string;
  fields?: FieldRequest[];
  includePurchaseFields?: boolean;
  includeSoldFields?: boolean;
  includeWarrantyFields?: boolean;
  name: string;
  notes?: string;
}

export interface TemplateResponse {
  defaultDescription: string;
  defaultInsured: boolean;
  defaultLifetimeWarranty: boolean;
  defaultLocationId: string | null;
  defaultManufacturer: string;
  defaultModelNumber: string;
  defaultName: string;
  defaultQuantity: number;
  defaultTagIds: string[];
  defaultWarrantyDetails: string;
  description: string;
  fields: FieldResponse[];
  id: string;
  includePurchaseFields: boolean;
  includeSoldFields: boolean;
  includeWarrantyFields: boolean;
  name: string;
  notes: string;
}

export interface TokenResponse {
  attachmentToken: string;
  expiresAt: string;
  token: string;
}

export interface TreeNodeResponse {
  children: TreeNodeResponse[];
  icon: string;
  id: string;
  isLocation: boolean;
  name: string;
}

export interface UpdateAISettingsRequest {
  anthropicKey?: string | null;
  anthropicModel?: string | null;
  geminiKey?: string | null;
  geminiModel?: string | null;
  openaiKey?: string | null;
  openaiModel?: string | null;
  /**
   * Provider: "gemini", "anthropic", "openai" o "" (la IA del servidor). El
   * dominio valida el nombre (identity.ParseAIProvider).
   */
  provider?: string | null;
  visionKey?: string | null;
}

export interface UpdateUserRequest {
  defaultGroupId?: string | null;
  email: string;
  name: string;
}

export interface UserResponse {
  createdAt: string;
  defaultGroupId: string | null;
  email: string;
  groupIds: string[];
  id: string;
  isSuperuser: boolean;
  name: string;
  oidc: boolean;
}

export interface ValueOverTimeResponse {
  end: string;
  entries: ValuePointResponse[];
  start: string;
}

export interface ValuePointResponse {
  date: string;
  name: string;
  value: number;
}

export interface VisionResponse {
  bestGuess: string;
  entities: string[];
  pages: string[];
}

export interface WipeInventoryRequest {
  wipeLocations?: boolean;
  wipeMaintenance?: boolean;
  wipeTags?: boolean;
}
