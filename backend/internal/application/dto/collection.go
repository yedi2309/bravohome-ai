package dto

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// GroupOut describe una colección.
type GroupOut struct {
	ID        vo.ID
	Name      string
	Currency  string
	Role      vo.MembershipRole
	CreatedAt time.Time
}

// GroupUpsertCmd crea o actualiza una colección.
type GroupUpsertCmd struct {
	Name     string
	Currency string
}

// Validate comprueba nombre y moneda.
func (c GroupUpsertCmd) Validate() error {
	var v domain.Validator
	v.Check(strings.TrimSpace(c.Name) != "", "name", "is required")
	v.Check(utf8.RuneCountInString(c.Name) <= identity.MaxGroupNameLength, "name", "is too long")
	if c.Currency != "" {
		_, err := vo.ParseCurrencyCode(c.Currency)
		v.Merge("", err)
	}
	return v.Err()
}

// MemberOut describe a un miembro.
type MemberOut struct {
	UserID vo.ID
	Name   string
	Email  string
	Role   vo.MembershipRole
}

// CreateInvitationCmd crea una invitación (uses 1..100).
type CreateInvitationCmd struct {
	Uses      int
	ExpiresAt time.Time
}

// Validate comprueba usos y caducidad.
func (c CreateInvitationCmd) Validate(now time.Time) error {
	var v domain.Validator
	v.Check(c.Uses >= identity.MinInvitationUses && c.Uses <= identity.MaxInvitationUses, "uses", "must be between 1 and 100")
	v.Check(c.ExpiresAt.After(now), "expiresAt", "must be in the future")
	return v.Err()
}

// InvitationOut describe una invitación sin su token.
type InvitationOut struct {
	ID        vo.ID
	ExpiresAt time.Time
	Uses      int
}

// InvitationCreated incluye el token en claro, mostrado una única vez.
type InvitationCreated struct {
	InvitationOut
	Token string
}

// GroupStatistics son los totales de una colección.
type GroupStatistics struct {
	TotalUsers        int
	TotalItems        int
	TotalLocations    int
	TotalTags         int
	TotalItemPrice    float64
	TotalWithWarranty int
}

// ValueOverTime es la serie de valor de compra acumulado.
type ValueOverTime struct {
	Start  vo.DateOnly
	End    vo.DateOnly
	Points []ValuePoint
}

// ValuePoint es un punto de la serie.
type ValuePoint struct {
	Date  vo.DateOnly
	Value float64
	Name  string
}

// OrganizerTotal es un total agregado por ubicación o etiqueta: el valor
// de compra (Total) y el número de artículos que lo componen (Count).
type OrganizerTotal struct {
	ID    vo.ID
	Name  string
	Total float64
	Count int
}

// AttachmentOut describe un adjunto.
type AttachmentOut struct {
	ID          vo.ID
	Type        media.AttachmentType
	Primary     bool
	Title       string
	MimeType    string
	ThumbnailID *vo.ID
}

// UploadAttachmentCmd sube un fichero a una entidad.
type UploadAttachmentCmd struct {
	EntityID vo.ID
	Title    string
	Type     media.AttachmentType
	Primary  bool
	MimeType string
	Size     int64
}

// Validate comprueba el tipo y el título.
func (c UploadAttachmentCmd) Validate() error {
	var v domain.Validator
	v.Check(c.Type.Valid() && c.Type != media.TypeThumbnail, "type", "is invalid")
	v.Check(utf8.RuneCountInString(c.Title) <= media.MaxTitleLength, "title", "is too long")
	v.Check(!c.Primary || c.Type == media.TypePhoto, "primary", "only photos can be primary")
	v.Check(c.Size > 0, "file", "is empty")
	return v.Err()
}

// UpdateAttachmentCmd cambia los metadatos de un adjunto.
type UpdateAttachmentCmd struct {
	EntityID vo.ID
	ID       vo.ID
	Title    string
	Type     media.AttachmentType
	Primary  bool
}

// AttachmentContent es un adjunto listo para servir.
type AttachmentContent struct {
	MimeType    string
	Title       string
	Inline      bool
	ExternalURL string
}

// ExportOut describe un trabajo de exportación o importación.
type ExportOut struct {
	ID        vo.ID
	Kind      transfer.Kind
	Status    transfer.Status
	Progress  int
	SizeBytes int64
	Error     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// WipeOptions controla el borrado total del inventario.
type WipeOptions struct {
	WipeTags        bool
	WipeLocations   bool
	WipeMaintenance bool
}

// ActionResult es el resultado de una acción de mantenimiento.
type ActionResult struct {
	Completed int
}

// ExportDownload es el ZIP de una exportación terminada.
type ExportDownload struct {
	FileName string
	Size     int64
}
