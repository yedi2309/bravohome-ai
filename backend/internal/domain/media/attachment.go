// Package media modela adjuntos (fotos, manuales, garantías, recibos),
// miniaturas y las reglas de tipos seguros para servirlos.
package media

import (
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// AttachmentType clasifica un adjunto.
type AttachmentType string

const (
	TypePhoto      AttachmentType = "photo"
	TypeManual     AttachmentType = "manual"
	TypeWarranty   AttachmentType = "warranty"
	TypeAttachment AttachmentType = "attachment"
	TypeReceipt    AttachmentType = "receipt"
	TypeThumbnail  AttachmentType = "thumbnail"
)

// Valid indica si el tipo es conocido.
func (t AttachmentType) Valid() bool {
	switch t {
	case TypePhoto, TypeManual, TypeWarranty, TypeAttachment, TypeReceipt, TypeThumbnail:
		return true
	}
	return false
}

// ExternalLinkMime marca un adjunto que es un enlace externo.
const ExternalLinkMime = "link/url"

// MaxTitleLength limita el título de un adjunto.
const MaxTitleLength = 255

// Attachment es un fichero o enlace asociado a una entidad.
//
// Una miniatura es un Attachment de tipo thumbnail sin entidad (EntityID nil),
// enlazado desde el original mediante ThumbnailID (relación 1:1).
type Attachment struct {
	ID          vo.ID
	EntityID    *vo.ID
	ThumbnailID *vo.ID
	Type        AttachmentType
	Primary     bool
	Title       string
	Path        string
	MimeType    string
}

// Validate comprueba las invariantes del adjunto.
func (a *Attachment) Validate() error {
	var v domain.Validator
	v.Check(a.Type.Valid(), "type", "must be photo, manual, warranty, attachment, receipt or thumbnail")
	v.Check(utf8.RuneCountInString(a.Title) <= MaxTitleLength, "title", "is too long")
	v.Check(a.Path != "", "path", "is required")
	if a.Type == TypeThumbnail {
		v.Check(a.EntityID == nil, "entityId", "a thumbnail must not belong to an entity")
		v.Check(a.ThumbnailID == nil, "thumbnailId", "a thumbnail cannot have a thumbnail")
		v.Check(!a.Primary, "primary", "a thumbnail cannot be primary")
	} else {
		v.Check(a.EntityID != nil, "entityId", "is required")
	}
	v.Check(!a.Primary || a.Type == TypePhoto, "primary", "only photos can be primary")
	return v.Err()
}

// IsExternalLink indica si el adjunto es un enlace externo.
func (a *Attachment) IsExternalLink() bool { return a.MimeType == ExternalLinkMime }

// IsImage indica si el adjunto es una imagen.
func (a *Attachment) IsImage() bool { return strings.HasPrefix(a.MimeType, "image/") }

// NeedsThumbnail indica si se debe generar miniatura.
func (a *Attachment) NeedsThumbnail() bool {
	return a.Type != TypeThumbnail && a.ThumbnailID == nil && IsThumbnailable(a.MimeType)
}

// PickPrimary decide qué foto queda como principal: si ya hay una se
// conserva; si no, la primera foto. Devuelve nil si no hay fotos.
func PickPrimary(attachments []Attachment) *vo.ID {
	var first *vo.ID
	for i := range attachments {
		a := &attachments[i]
		if a.Type != TypePhoto {
			continue
		}
		if a.Primary {
			id := a.ID
			return &id
		}
		if first == nil {
			id := a.ID
			first = &id
		}
	}
	return first
}
