package out

import (
	"context"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	"github.com/yedi2309/bravohome-ai/backend/internal/shared"
)

// Los 14 repositorios de BravoHome. Todos devuelven domain.ErrNotFound cuando
// el registro no existe o pertenece a otra colección (sin distinguir ambos
// casos, para no filtrar existencia).

// --- Identidad (ligados al usuario) ----------------------------------------

// UserRepository gestiona cuentas. No es multi-tenant: un usuario pertenece a
// varias colecciones.
type UserRepository interface {
	FindByID(ctx context.Context, id vo.ID) (identity.User, error)
	FindByEmail(ctx context.Context, email vo.Email) (identity.User, error)
	FindByOIDC(ctx context.Context, issuer, subject string) (identity.User, error)
	Create(ctx context.Context, u identity.User) (identity.User, error)
	Update(ctx context.Context, u identity.User) (identity.User, error)
	UpdatePassword(ctx context.Context, id vo.ID, hash string) error
	UpdateSettings(ctx context.Context, id vo.ID, settings []byte) error
	Delete(ctx context.Context, id vo.ID) error
	Count(ctx context.Context) (int, error)
}

// TokenRepository gestiona tokens de sesión y de restablecimiento de
// contraseña. Busca siempre por hash, nunca por el token en claro.
type TokenRepository interface {
	CreateSession(ctx context.Context, t identity.AuthToken) error
	FindSessionByHash(ctx context.Context, hash []byte) (identity.AuthToken, error)
	DeleteSession(ctx context.Context, hash []byte) error
	// DeleteSessionByID revoca una sesión del usuario (logout). Devuelve
	// domain.ErrNotFound si no existe o es de otro usuario.
	DeleteSessionByID(ctx context.Context, userID, id vo.ID) error
	DeleteAllSessions(ctx context.Context, userID vo.ID) error
	DeleteSessionsExcept(ctx context.Context, userID vo.ID, keep []vo.ID) error
	PurgeExpiredSessions(ctx context.Context, now time.Time) (int, error)

	CreateReset(ctx context.Context, t identity.PasswordResetToken) error
	FindResetByHash(ctx context.Context, hash []byte) (identity.PasswordResetToken, error)
	MarkResetUsed(ctx context.Context, id vo.ID, at time.Time) error
	PurgeExpiredResets(ctx context.Context, now time.Time) (int, error)
}

// APIKeyRepository gestiona API keys de un usuario.
type APIKeyRepository interface {
	Create(ctx context.Context, k identity.APIKey) error
	FindByHash(ctx context.Context, hash []byte) (identity.APIKey, error)
	ListByUser(ctx context.Context, userID vo.ID) ([]identity.APIKey, error)
	Delete(ctx context.Context, userID, id vo.ID) error
	TouchLastUsed(ctx context.Context, id vo.ID, at time.Time) error
}

// --- Colecciones ------------------------------------------------------------

// GroupRepository gestiona colecciones y pertenencias.
type GroupRepository interface {
	Create(ctx context.Context, g identity.Group, owner vo.ID) (identity.Group, error)
	Get(ctx context.Context, tenant vo.TenantID) (identity.Group, error)
	Update(ctx context.Context, tenant vo.TenantID, g identity.Group) (identity.Group, error)
	Delete(ctx context.Context, tenant vo.TenantID) error

	ListForUser(ctx context.Context, userID vo.ID) ([]identity.Group, error)
	Membership(ctx context.Context, tenant vo.TenantID, userID vo.ID) (identity.Membership, error)
	Members(ctx context.Context, tenant vo.TenantID) ([]identity.Membership, error)
	AddMember(ctx context.Context, m identity.Membership) error
	RemoveMember(ctx context.Context, tenant vo.TenantID, userID vo.ID) error
	CountOwners(ctx context.Context, tenant vo.TenantID) (int, error)
	HasUserData(ctx context.Context, tenant vo.TenantID) (bool, error)
}

// InvitationRepository gestiona invitaciones a colecciones.
type InvitationRepository interface {
	Create(ctx context.Context, inv identity.Invitation) error
	List(ctx context.Context, tenant vo.TenantID) ([]identity.Invitation, error)
	Delete(ctx context.Context, tenant vo.TenantID, id vo.ID) error
	// FindByHash es la única búsqueda sin tenant: el token identifica la
	// colección. Debe usarse dentro de una transacción junto con Save.
	FindByHash(ctx context.Context, hash []byte) (identity.Invitation, error)
	Save(ctx context.Context, inv identity.Invitation) error
	PurgeExpired(ctx context.Context, now time.Time) (int, error)
}

// --- Inventario -------------------------------------------------------------

// EntityRepository gestiona entidades unificadas (artículos y ubicaciones).
type EntityRepository interface {
	FindByID(ctx context.Context, tenant vo.TenantID, id vo.ID) (entity.Entity, error)
	FindByAssetID(ctx context.Context, tenant vo.TenantID, asset vo.AssetID) ([]entity.Entity, error)
	FindByImportRef(ctx context.Context, tenant vo.TenantID, ref string) (entity.Entity, error)
	Create(ctx context.Context, tenant vo.TenantID, e entity.Entity) (entity.Entity, error)
	Update(ctx context.Context, tenant vo.TenantID, e entity.Entity) (entity.Entity, error)
	Delete(ctx context.Context, tenant vo.TenantID, id vo.ID) error

	// List aplica filtros sin texto libre; el texto lo resuelve SearchEngine,
	// que devuelve IDs que se pasan en restrictTo (nil = sin restricción).
	List(ctx context.Context, tenant vo.TenantID, q dto.EntityQuery, restrictTo []vo.ID) (shared.PageResult[entity.Entity], float64, error)
	Nodes(ctx context.Context, tenant vo.TenantID, ids []vo.ID) ([]entity.Node, error)
	Ancestors(ctx context.Context, tenant vo.TenantID, id vo.ID) ([]vo.ID, error)
	Children(ctx context.Context, tenant vo.TenantID, parent vo.ID) ([]entity.Node, error)
	Tree(ctx context.Context, tenant vo.TenantID, withItems bool) ([]dto.TreeNode, error)
	ClearLocationOverride(ctx context.Context, tenant vo.TenantID, ids []vo.ID) error
	CountReferencingAsLocation(ctx context.Context, tenant vo.TenantID, id vo.ID) (int, error)

	SetTags(ctx context.Context, tenant vo.TenantID, id vo.ID, tagIDs []vo.ID) error
	TagIDs(ctx context.Context, tenant vo.TenantID, id vo.ID) ([]vo.ID, error)
	// TagIDsByEntity devuelve las etiquetas de varias entidades en una sola
	// consulta (listados). Las entidades sin etiquetas no aparecen en el mapa.
	TagIDsByEntity(ctx context.Context, tenant vo.TenantID, ids []vo.ID) (map[vo.ID][]vo.ID, error)

	NextAssetID(ctx context.Context, tenant vo.TenantID) (vo.AssetID, error)
	EntitiesWithoutAssetID(ctx context.Context, tenant vo.TenantID) ([]vo.ID, error)
	SetAssetID(ctx context.Context, tenant vo.TenantID, id vo.ID, asset vo.AssetID) error
	// TenantsWithoutAssetID recorre todas las colecciones (ensureAssetIDs al
	// arrancar) y devuelve las que tienen entidades con asset_id == 0.
	TenantsWithoutAssetID(ctx context.Context) ([]vo.TenantID, error)
	// NormalizeDates pone a medianoche UTC las fechas de compra, venta y
	// garantía que tengan hora (datos importados de versiones antiguas) y
	// devuelve las entidades corregidas.
	NormalizeDates(ctx context.Context, tenant vo.TenantID) (int, error)

	FieldNames(ctx context.Context, tenant vo.TenantID) ([]string, error)
	FieldValues(ctx context.Context, tenant vo.TenantID, field string) ([]string, error)
	WipeInventory(ctx context.Context, tenant vo.TenantID, opts dto.WipeOptions) (int, error)
}

// EntityTypeRepository gestiona tipos de entidad.
type EntityTypeRepository interface {
	List(ctx context.Context, tenant vo.TenantID) ([]entity.EntityType, error)
	FindByID(ctx context.Context, tenant vo.TenantID, id vo.ID) (entity.EntityType, error)
	Create(ctx context.Context, tenant vo.TenantID, t entity.EntityType) (entity.EntityType, error)
	Update(ctx context.Context, tenant vo.TenantID, t entity.EntityType) (entity.EntityType, error)
	Delete(ctx context.Context, tenant vo.TenantID, id vo.ID) error
	CountEntities(ctx context.Context, tenant vo.TenantID, id vo.ID) (int, error)
}

// TagRepository gestiona etiquetas.
type TagRepository interface {
	List(ctx context.Context, tenant vo.TenantID) ([]taxonomy.Tag, error)
	FindByID(ctx context.Context, tenant vo.TenantID, id vo.ID) (taxonomy.Tag, error)
	Create(ctx context.Context, tenant vo.TenantID, t taxonomy.Tag) (taxonomy.Tag, error)
	Update(ctx context.Context, tenant vo.TenantID, t taxonomy.Tag) (taxonomy.Tag, error)
	Delete(ctx context.Context, tenant vo.TenantID, id vo.ID) error
	// ParentMap devuelve hijo -> padre de todas las etiquetas de la colección,
	// para validar profundidad y ciclos en el dominio.
	ParentMap(ctx context.Context, tenant vo.TenantID) (map[vo.ID]vo.ID, error)
	CountEntities(ctx context.Context, tenant vo.TenantID) (map[vo.ID]int, error)
}

// TemplateRepository gestiona plantillas de artículos.
type TemplateRepository interface {
	List(ctx context.Context, tenant vo.TenantID) ([]taxonomy.EntityTemplate, error)
	FindByID(ctx context.Context, tenant vo.TenantID, id vo.ID) (taxonomy.EntityTemplate, error)
	Create(ctx context.Context, tenant vo.TenantID, t taxonomy.EntityTemplate) (taxonomy.EntityTemplate, error)
	Update(ctx context.Context, tenant vo.TenantID, t taxonomy.EntityTemplate) (taxonomy.EntityTemplate, error)
	Delete(ctx context.Context, tenant vo.TenantID, id vo.ID) error
}

// AttachmentRepository gestiona adjuntos y miniaturas.
type AttachmentRepository interface {
	ListByEntity(ctx context.Context, tenant vo.TenantID, entityID vo.ID) ([]media.Attachment, error)
	// PhotosByEntity devuelve las fotos de varias entidades en una sola
	// consulta (miniaturas de los listados), por orden de creación. Las
	// entidades sin fotos no aparecen en el mapa.
	PhotosByEntity(ctx context.Context, tenant vo.TenantID, ids []vo.ID) (map[vo.ID][]media.Attachment, error)
	FindByID(ctx context.Context, tenant vo.TenantID, entityID, id vo.ID) (media.Attachment, error)
	Create(ctx context.Context, tenant vo.TenantID, a media.Attachment) (media.Attachment, error)
	Update(ctx context.Context, tenant vo.TenantID, a media.Attachment) (media.Attachment, error)
	Delete(ctx context.Context, tenant vo.TenantID, entityID, id vo.ID) error
	SetPrimary(ctx context.Context, tenant vo.TenantID, entityID, id vo.ID) error
	LinkThumbnail(ctx context.Context, tenant vo.TenantID, attachmentID vo.ID, thumb media.Attachment) error
	MissingThumbnails(ctx context.Context, tenant vo.TenantID) ([]media.Attachment, error)
	CountByPath(ctx context.Context, path string) (int, error)
	// Paths devuelve las rutas de blob de todos los adjuntos y miniaturas de
	// la colección (para borrar los blobs que queden sin referencia).
	Paths(ctx context.Context, tenant vo.TenantID) ([]string, error)
}

// MaintenanceRepository gestiona entradas de mantenimiento.
type MaintenanceRepository interface {
	ListByEntity(ctx context.Context, tenant vo.TenantID, entityID vo.ID, f maintenance.StatusFilter) ([]maintenance.Entry, error)
	List(ctx context.Context, tenant vo.TenantID, f maintenance.StatusFilter) ([]maintenance.Entry, error)
	FindByID(ctx context.Context, tenant vo.TenantID, id vo.ID) (maintenance.Entry, error)
	Create(ctx context.Context, tenant vo.TenantID, e maintenance.Entry) (maintenance.Entry, error)
	Update(ctx context.Context, tenant vo.TenantID, e maintenance.Entry) (maintenance.Entry, error)
	Delete(ctx context.Context, tenant vo.TenantID, id vo.ID) error
	// DueOn recorre todas las colecciones para el envío diario de las 08:00;
	// devuelve cada entrada con su colección.
	DueOn(ctx context.Context, day vo.DateOnly) ([]DueMaintenance, error)
}

// DueMaintenance es un mantenimiento pendiente para notificar.
type DueMaintenance struct {
	Tenant     vo.TenantID
	Entry      maintenance.Entry
	EntityName string
}

// NotifierRepository gestiona notifiers.
type NotifierRepository interface {
	ListByUser(ctx context.Context, tenant vo.TenantID, userID vo.ID) ([]maintenance.Notifier, error)
	ListActive(ctx context.Context, tenant vo.TenantID) ([]maintenance.Notifier, error)
	FindByID(ctx context.Context, tenant vo.TenantID, userID, id vo.ID) (maintenance.Notifier, error)
	Create(ctx context.Context, tenant vo.TenantID, n maintenance.Notifier) (maintenance.Notifier, error)
	Update(ctx context.Context, tenant vo.TenantID, n maintenance.Notifier) (maintenance.Notifier, error)
	Delete(ctx context.Context, tenant vo.TenantID, userID, id vo.ID) error
}

// ExportRepository gestiona trabajos de exportación e importación.
type ExportRepository interface {
	Create(ctx context.Context, tenant vo.TenantID, j transfer.Job) error
	FindByID(ctx context.Context, tenant vo.TenantID, id vo.ID) (transfer.Job, error)
	List(ctx context.Context, tenant vo.TenantID) ([]transfer.Job, error)
	Save(ctx context.Context, tenant vo.TenantID, j transfer.Job) error
	Delete(ctx context.Context, tenant vo.TenantID, id vo.ID) error
	Purgeable(ctx context.Context, now time.Time) ([]transfer.Job, error)
}

// SnapshotRepository lee y escribe de una vez las 10 tablas de una colección
// (backups ZIP). No es uno de los 14 repositorios: opera sobre la colección
// entera y solo lo usan los trabajos de exportación e importación.
type SnapshotRepository interface {
	// Dump devuelve todos los datos de la colección con rutas absolutas.
	Dump(ctx context.Context, tenant vo.TenantID) (transfer.Snapshot, error)
	// Restore sustituye los datos de la colección por s, que ya debe estar
	// remapeada a tenant (transfer.Snapshot.Remap). Falla con
	// domain.ErrConflict si la colección tiene artículos. Debe llamarse
	// dentro de UnitOfWork.WithinTx.
	Restore(ctx context.Context, tenant vo.TenantID, s transfer.Snapshot) error
}

// StatisticsRepository calcula agregados de solo lectura de una colección
// (GET /groups/statistics*). No es uno de los 14 repositorios de escritura:
// no modifica datos y filtra siempre por la colección.
type StatisticsRepository interface {
	// Totals devuelve usuarios, artículos, ubicaciones, etiquetas, valor de
	// compra (artículos no archivados ni vendidos) y artículos con garantía
	// vigente en today o de por vida.
	Totals(ctx context.Context, tenant vo.TenantID, today vo.DateOnly) (dto.GroupStatistics, error)
	// Purchases devuelve las compras con fecha hasta end (incluida), en orden
	// cronológico. Value es el precio de compra de cada artículo.
	Purchases(ctx context.Context, tenant vo.TenantID, end vo.DateOnly) ([]dto.ValuePoint, error)
	// ValueByLocation suma el precio de compra de los artículos que cuentan
	// para el valor, agrupados por su ubicación efectiva.
	ValueByLocation(ctx context.Context, tenant vo.TenantID) ([]dto.OrganizerTotal, error)
	// ValueByTag suma el precio de compra de los artículos de cada etiqueta.
	ValueByTag(ctx context.Context, tenant vo.TenantID) ([]dto.OrganizerTotal, error)
}

// LabelTemplateRepository gestiona plantillas de etiquetas. Las consultas
// devuelven solo las propias del usuario o las compartidas en la colección.
type LabelTemplateRepository interface {
	ListVisible(ctx context.Context, tenant vo.TenantID, userID vo.ID) ([]labeling.LabelTemplate, error)
	FindByID(ctx context.Context, tenant vo.TenantID, id vo.ID) (labeling.LabelTemplate, error)
	Create(ctx context.Context, tenant vo.TenantID, t labeling.LabelTemplate) (labeling.LabelTemplate, error)
	Update(ctx context.Context, tenant vo.TenantID, t labeling.LabelTemplate) (labeling.LabelTemplate, error)
	Delete(ctx context.Context, tenant vo.TenantID, id vo.ID) error
}

// AICredentialRepository guarda las claves de IA de cada usuario como un
// único blob ya cifrado (ADR-021). Un blob nil significa que no hay claves.
// Está ligado al usuario, no a la colección: las claves son personales.
type AICredentialRepository interface {
	GetAICredentials(ctx context.Context, userID vo.ID) ([]byte, error)
	SetAICredentials(ctx context.Context, userID vo.ID, sealed []byte) error
}
