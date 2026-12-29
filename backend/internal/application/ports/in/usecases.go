// Package in define los puertos de entrada: las interfaces de los casos de
// uso que consumen los adaptadores de entrada (HTTP v1, WebSocket, CLI y
// workers). Ningún adaptador de entrada accede a repositorios ni a SQL.
//
// Convención: las operaciones sobre datos de una colección reciben un
// dto.Actor, que lleva el usuario, la colección resuelta y su rol. Los casos
// de uso vuelven a comprobar permisos aunque el middleware ya lo haya hecho.
package in

import (
	"context"
	"io"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// AuthUseCase cubre registro, login, sesiones y recuperación (UC1–UC3).
type AuthUseCase interface {
	Register(ctx context.Context, cmd dto.RegisterCmd) error
	Login(ctx context.Context, cmd dto.LoginCmd) (dto.SessionTokens, error)
	StartOIDC(ctx context.Context) (dto.OIDCStart, error)
	CompleteOIDC(ctx context.Context, cmd dto.OIDCCallbackCmd) (dto.SessionTokens, error)
	Logout(ctx context.Context, actor dto.Actor) error
	LogoutAll(ctx context.Context, actor dto.Actor) error
	Refresh(ctx context.Context, actor dto.Actor) (dto.SessionTokens, error)
	ForgotPassword(ctx context.Context, cmd dto.ForgotPasswordCmd) error
	ResetPassword(ctx context.Context, cmd dto.ResetPasswordCmd) error
	// IssueResetLink genera un enlace de restablecimiento para la CLI offline.
	IssueResetLink(ctx context.Context, email string) (url string, err error)
}

// Principal es la identidad resuelta a partir de un token o una API key.
type Principal struct {
	UserID    vo.ID
	TokenID   vo.ID
	TokenRole vo.AuthRole
	ViaAPIKey bool
	ExpiresAt time.Time
}

// SessionResolver lo usa el middleware de autenticación y tenant.
type SessionResolver interface {
	// ResolveSession valida un token de sesión opaco.
	ResolveSession(ctx context.Context, token string) (Principal, error)
	// ResolveAPIKey valida una API key "bh_..." (solo desde Authorization).
	ResolveAPIKey(ctx context.Context, key string) (Principal, error)
	// ResolveTenant elige la colección (X-Tenant, ?tenant o la colección por
	// defecto) y comprueba la pertenencia. Devuelve el actor completo o
	// domain.ErrForbidden.
	ResolveTenant(ctx context.Context, p Principal, requested *vo.ID) (dto.Actor, error)
}

// UserUseCase gestiona el perfil, preferencias y API keys (UC4).
type UserUseCase interface {
	Self(ctx context.Context, actor dto.Actor) (dto.UserOut, error)
	Update(ctx context.Context, actor dto.Actor, cmd dto.UpdateUserCmd) (dto.UserOut, error)
	Delete(ctx context.Context, actor dto.Actor) error
	ChangePassword(ctx context.Context, actor dto.Actor, cmd dto.ChangePasswordCmd) error
	Settings(ctx context.Context, actor dto.Actor) ([]byte, error)
	SaveSettings(ctx context.Context, actor dto.Actor, raw []byte) error
	ListAPIKeys(ctx context.Context, actor dto.Actor) ([]dto.APIKeyOut, error)
	CreateAPIKey(ctx context.Context, actor dto.Actor, cmd dto.CreateAPIKeyCmd) (dto.APIKeyCreated, error)
	RevokeAPIKey(ctx context.Context, actor dto.Actor, id vo.ID) error
}

// GroupUseCase gestiona colecciones, miembros, invitaciones y estadísticas
// (UC15, UC16).
type GroupUseCase interface {
	ListMine(ctx context.Context, actor dto.Actor) ([]dto.GroupOut, error)
	Create(ctx context.Context, actor dto.Actor, cmd dto.GroupUpsertCmd) (dto.GroupOut, error)
	Get(ctx context.Context, actor dto.Actor) (dto.GroupOut, error)
	Update(ctx context.Context, actor dto.Actor, cmd dto.GroupUpsertCmd) (dto.GroupOut, error)
	Delete(ctx context.Context, actor dto.Actor) error

	Members(ctx context.Context, actor dto.Actor) ([]dto.MemberOut, error)
	RemoveMember(ctx context.Context, actor dto.Actor, userID vo.ID) error
	Invitations(ctx context.Context, actor dto.Actor) ([]dto.InvitationOut, error)
	CreateInvitation(ctx context.Context, actor dto.Actor, cmd dto.CreateInvitationCmd) (dto.InvitationCreated, error)
	DeleteInvitation(ctx context.Context, actor dto.Actor, id vo.ID) error
	AcceptInvitation(ctx context.Context, userID vo.ID, token string) (dto.GroupOut, error)

	Statistics(ctx context.Context, actor dto.Actor) (dto.GroupStatistics, error)
	PurchasePriceOverTime(ctx context.Context, actor dto.Actor, start, end vo.DateOnly) (dto.ValueOverTime, error)
	TotalsByLocation(ctx context.Context, actor dto.Actor) ([]dto.OrganizerTotal, error)
	TotalsByTag(ctx context.Context, actor dto.Actor) ([]dto.OrganizerTotal, error)
}

// GroupBootstrapper crea los datos iniciales de una colección nueva: tipos
// Item y Location, 8 ubicaciones y 6 etiquetas.
type GroupBootstrapper interface {
	Bootstrap(ctx context.Context, tenant vo.TenantID) error
}

// EntityUseCase gestiona el inventario unificado (UC5, UC6, UC9).
type EntityUseCase interface {
	Search(ctx context.Context, actor dto.Actor, q dto.EntityQuery) (dto.EntityListResult, error)
	Get(ctx context.Context, actor dto.Actor, id vo.ID) (dto.EntityOut, error)
	Create(ctx context.Context, actor dto.Actor, cmd dto.EntityCreateCmd) (dto.EntityOut, error)
	Update(ctx context.Context, actor dto.Actor, cmd dto.EntityUpdateCmd) (dto.EntityOut, error)
	Patch(ctx context.Context, actor dto.Actor, cmd dto.EntityPatchCmd) (dto.EntityOut, error)
	Delete(ctx context.Context, actor dto.Actor, id vo.ID) error
	Duplicate(ctx context.Context, actor dto.Actor, cmd dto.DuplicateCmd) (dto.EntityOut, error)
	Path(ctx context.Context, actor dto.Actor, id vo.ID) ([]dto.PathItem, error)
	Tree(ctx context.Context, actor dto.Actor, withItems bool) ([]dto.TreeNode, error)
	ResolveAsset(ctx context.Context, actor dto.Actor, asset vo.AssetID) ([]dto.EntitySummary, error)
	FieldNames(ctx context.Context, actor dto.Actor) ([]string, error)
	FieldValues(ctx context.Context, actor dto.Actor, field string) (dto.FieldValues, error)
}

// TransferUseCase cubre CSV, backups ZIP y reportes (UC17).
type TransferUseCase interface {
	ImportCSV(ctx context.Context, actor dto.Actor, r io.Reader) (dto.ImportResult, error)
	ExportCSV(ctx context.Context, actor dto.Actor, w io.Writer) error
	BillOfMaterials(ctx context.Context, actor dto.Actor, w io.Writer) error

	StartExport(ctx context.Context, actor dto.Actor) (dto.ExportOut, error)
	StartImport(ctx context.Context, actor dto.Actor, zip io.Reader) (dto.ExportOut, error)
	ListJobs(ctx context.Context, actor dto.Actor) ([]dto.ExportOut, error)
	GetJob(ctx context.Context, actor dto.Actor, id vo.ID) (dto.ExportOut, error)
	DownloadExport(ctx context.Context, actor dto.Actor, id vo.ID) (dto.ExportDownload, io.ReadCloser, error)
	DeleteJob(ctx context.Context, actor dto.Actor, id vo.ID) error
}

// AttachmentUseCase gestiona adjuntos (UC8).
type AttachmentUseCase interface {
	Upload(ctx context.Context, actor dto.Actor, cmd dto.UploadAttachmentCmd, r io.Reader) (dto.AttachmentOut, error)
	AddExternalLink(ctx context.Context, actor dto.Actor, entityID vo.ID, title, url string) (dto.AttachmentOut, error)
	Open(ctx context.Context, actor dto.Actor, entityID, id vo.ID) (dto.AttachmentContent, io.ReadCloser, error)
	Update(ctx context.Context, actor dto.Actor, cmd dto.UpdateAttachmentCmd) (dto.AttachmentOut, error)
	Delete(ctx context.Context, actor dto.Actor, entityID, id vo.ID) error
}

// TaxonomyUseCase gestiona tipos de entidad, etiquetas y plantillas (UC7, UC14, UC15).
type TaxonomyUseCase interface {
	EntityTypes(ctx context.Context, actor dto.Actor) ([]dto.EntityTypeOut, error)
	SaveEntityType(ctx context.Context, actor dto.Actor, cmd dto.EntityTypeCmd) (dto.EntityTypeOut, error)
	DeleteEntityType(ctx context.Context, actor dto.Actor, id vo.ID) error

	Tags(ctx context.Context, actor dto.Actor) ([]dto.TagOut, error)
	Tag(ctx context.Context, actor dto.Actor, id vo.ID) (dto.TagOut, error)
	SaveTag(ctx context.Context, actor dto.Actor, cmd dto.TagCmd) (dto.TagOut, error)
	DeleteTag(ctx context.Context, actor dto.Actor, id vo.ID) error

	Templates(ctx context.Context, actor dto.Actor) ([]dto.TemplateOut, error)
	Template(ctx context.Context, actor dto.Actor, id vo.ID) (dto.TemplateOut, error)
	SaveTemplate(ctx context.Context, actor dto.Actor, cmd dto.TemplateCmd) (dto.TemplateOut, error)
	DeleteTemplate(ctx context.Context, actor dto.Actor, id vo.ID) error
	CreateFromTemplate(ctx context.Context, actor dto.Actor, cmd dto.CreateFromTemplateCmd) (dto.EntityOut, error)
}

// MaintenanceUseCase gestiona mantenimientos y notifiers (UC14, UC16).
type MaintenanceUseCase interface {
	ListForEntity(ctx context.Context, actor dto.Actor, entityID vo.ID, f maintenance.StatusFilter) ([]dto.MaintenanceOut, error)
	List(ctx context.Context, actor dto.Actor, f maintenance.StatusFilter) ([]dto.MaintenanceOut, error)
	Save(ctx context.Context, actor dto.Actor, cmd dto.MaintenanceCmd) (dto.MaintenanceOut, error)
	Delete(ctx context.Context, actor dto.Actor, id vo.ID) error

	Notifiers(ctx context.Context, actor dto.Actor) ([]dto.NotifierOut, error)
	SaveNotifier(ctx context.Context, actor dto.Actor, cmd dto.NotifierCmd) (dto.NotifierOut, error)
	DeleteNotifier(ctx context.Context, actor dto.Actor, id vo.ID) error
	TestNotifier(ctx context.Context, actor dto.Actor, url string) error
	// SendDueNotifications lo invoca el scheduler cada hora; notifica a las 08:00.
	SendDueNotifications(ctx context.Context, now time.Time) (int, error)
}

// LabelUseCase gestiona plantillas de etiquetas, render e impresión (UC12, UC13).
type LabelUseCase interface {
	List(ctx context.Context, actor dto.Actor) ([]dto.LabelTemplateOut, error)
	Get(ctx context.Context, actor dto.Actor, id vo.ID) (dto.LabelTemplateOut, error)
	Save(ctx context.Context, actor dto.Actor, cmd dto.LabelTemplateCmd) (dto.LabelTemplateOut, error)
	Delete(ctx context.Context, actor dto.Actor, id vo.ID) error
	Duplicate(ctx context.Context, actor dto.Actor, id vo.ID) (dto.LabelTemplateOut, error)
	Preview(ctx context.Context, actor dto.Actor, id vo.ID, sampleEntity *vo.ID) (dto.RenderedLabel, error)
	Render(ctx context.Context, actor dto.Actor, cmd dto.RenderCmd) (dto.RenderedLabel, error)
	RenderAssets(ctx context.Context, actor dto.Actor, cmd dto.RenderAssetsCmd) (dto.RenderedLabel, error)
	Print(ctx context.Context, actor dto.Actor, cmd dto.PrintCmd) error
	// QuickLabel admite tokens de rol attachments salvo con Print.
	QuickLabel(ctx context.Context, actor dto.Actor, cmd dto.QuickLabelCmd) (dto.RenderedLabel, error)
	QRCode(ctx context.Context, actor dto.Actor, data string) (dto.RenderedLabel, error)
	Presets() []labeling.Preset
	BarcodeFormats() []labeling.BarcodeFormat
}

// ProductUseCase cubre IA, códigos de barras e iconos (UC10, UC11).
type ProductUseCase interface {
	AILookup(ctx context.Context, actor dto.Actor, cmd dto.AILookupCmd) (dto.ProductSuggestion, error)
	PictureLookup(ctx context.Context, actor dto.Actor, cmd dto.PictureLookupCmd) (dto.PictureSuggestion, error)
	BarcodeLookup(ctx context.Context, actor dto.Actor, ean string) ([]dto.BarcodeProduct, error)
	SearchImages(ctx context.Context, actor dto.Actor, cmd dto.ImageSearchCmd) ([]dto.ImageCandidate, error)
	CreateLocationIcon(ctx context.Context, actor dto.Actor, cmd dto.LocationIconCmd) (vo.IconRef, error)
	OpenLocationIcon(ctx context.Context, actor dto.Actor, file string) (mime string, r io.ReadCloser, err error)
}

// ActionsUseCase cubre las acciones de mantenimiento de la colección (UC18).
type ActionsUseCase interface {
	EnsureAssetIDs(ctx context.Context, actor dto.Actor) (dto.ActionResult, error)
	ZeroItemTimeFields(ctx context.Context, actor dto.Actor) (dto.ActionResult, error)
	EnsureImportRefs(ctx context.Context, actor dto.Actor) (dto.ActionResult, error)
	SetPrimaryPhotos(ctx context.Context, actor dto.Actor) (dto.ActionResult, error)
	CreateMissingThumbnails(ctx context.Context, actor dto.Actor) (dto.ActionResult, error)
	WipeInventory(ctx context.Context, actor dto.Actor, opts dto.WipeOptions) (dto.ActionResult, error)
}

// JobRunner procesa los mensajes de las colas de trabajos asíncronos
// (workers PubSub). Un error se registra; el mensaje no se reintenta porque
// el estado del trabajo ya refleja el fallo.
type JobRunner interface {
	GenerateThumbnail(ctx context.Context, job dto.ThumbnailJob) error
	RunExport(ctx context.Context, job dto.TransferJob) error
	RunImport(ctx context.Context, job dto.TransferJob) error
}

// DemoSeeder crea la cuenta y los datos de ejemplo del modo demo.
type DemoSeeder interface {
	// SeedDemo es idempotente: si la cuenta demo ya existe no hace nada.
	SeedDemo(ctx context.Context) error
}

// HousekeepingUseCase agrupa las tareas recurrentes del scheduler.
type HousekeepingUseCase interface {
	// EnsureAllAssetIDs asigna Asset ID a las entidades que no lo tienen en
	// todas las colecciones (al arrancar).
	EnsureAllAssetIDs(ctx context.Context) (int, error)
	PurgeExpiredTokens(ctx context.Context, now time.Time) (int, error)
	PurgeExpiredResets(ctx context.Context, now time.Time) (int, error)
	PurgeExpiredInvitations(ctx context.Context, now time.Time) (int, error)
	PurgeStaleExports(ctx context.Context, now time.Time) (int, error)
}

// AISettingsUseCase gestiona las claves de IA externas de cada usuario
// (ADR-021). Las claves nunca salen del servidor: solo su estado.
type AISettingsUseCase interface {
	Get(ctx context.Context, actor dto.Actor) (dto.AISettingsOut, error)
	Update(ctx context.Context, actor dto.Actor, cmd dto.UpdateAISettingsCmd) (dto.AISettingsOut, error)
}
