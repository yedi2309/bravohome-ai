package entity

import (
	"strconv"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Warranty agrupa los datos de garantía.
type Warranty struct {
	Lifetime bool
	Expires  vo.DateOnly
	Details  string
}

// Purchase agrupa los datos de compra.
type Purchase struct {
	Date  vo.DateOnly
	From  string
	Price float64
}

// Sale agrupa los datos de venta.
type Sale struct {
	Date  vo.DateOnly
	To    string
	Price float64
	Notes string
}

// IsSold indica si hay datos de venta.
func (s Sale) IsSold() bool { return !s.Date.IsZero() || s.To != "" || s.Price > 0 }

// Entity es un artículo o una ubicación.
//
// ParentID define la jerarquía (una habitación dentro de otra, un accesorio
// dentro de un artículo). LocationID es un override disperso de ubicación,
// permitido solo cuando el padre es un artículo (ver CheckPlacement).
type Entity struct {
	ID                       vo.ID
	GroupID                  vo.TenantID
	TypeID                   vo.ID
	ParentID                 *vo.ID
	LocationID               *vo.ID
	Name                     string
	Description              string
	Icon                     vo.IconRef
	ImportRef                string
	Notes                    string
	Quantity                 float64
	Insured                  bool
	Archived                 bool
	AssetID                  vo.AssetID
	SyncChildEntityLocations bool
	SerialNumber             string
	ModelNumber              string
	Manufacturer             string
	Warranty                 Warranty
	Purchase                 Purchase
	Sale                     Sale
	Fields                   []Field
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

// Validate comprueba las invariantes locales de la entidad (sin consultar
// otras entidades; las reglas de jerarquía están en invariants.go).
func (e *Entity) Validate() error {
	var v domain.Validator
	v.Check(!e.GroupID.IsZero(), "groupId", "is required")
	v.Check(!e.TypeID.IsZero(), "entityTypeId", "is required")
	checkName(&v, "name", e.Name)
	checkLen(&v, "description", e.Description, MaxDescriptionLength)
	checkLen(&v, "importRef", e.ImportRef, MaxShortTextLength)
	checkLen(&v, "notes", e.Notes, MaxNotesLength)
	checkLen(&v, "serialNumber", e.SerialNumber, MaxShortTextLength)
	checkLen(&v, "modelNumber", e.ModelNumber, MaxShortTextLength)
	checkLen(&v, "manufacturer", e.Manufacturer, MaxShortTextLength)
	checkLen(&v, "purchaseFrom", e.Purchase.From, MaxShortTextLength)
	checkLen(&v, "soldTo", e.Sale.To, MaxShortTextLength)
	checkLen(&v, "soldNotes", e.Sale.Notes, MaxNotesLength)
	checkLen(&v, "warrantyDetails", e.Warranty.Details, MaxLongTextLength)
	v.Check(e.Quantity >= 0, "quantity", "must be zero or positive")
	v.Check(e.Purchase.Price >= 0, "purchasePrice", "must be zero or positive")
	v.Check(e.Sale.Price >= 0, "soldPrice", "must be zero or positive")
	v.Check(e.AssetID >= 0, "assetId", "must be zero or positive")
	if e.ParentID != nil {
		v.Check(*e.ParentID != e.ID, "parentId", "an entity cannot be its own parent")
	}
	if e.LocationID != nil {
		v.Check(*e.LocationID != e.ID, "locationId", "an entity cannot be its own location")
		v.Check(e.ParentID != nil, "locationId", "requires a parent item")
	}
	if !e.Sale.Date.IsZero() && !e.Purchase.Date.IsZero() {
		v.Check(!e.Sale.Date.Before(e.Purchase.Date), "soldDate", "cannot be before purchase date")
	}
	for i, f := range e.Fields {
		v.Merge("fields."+strconv.Itoa(i), f.Validate())
	}
	return v.Err()
}

// DuplicateOptions controla qué se copia al duplicar una entidad.
type DuplicateOptions struct {
	CopyMaintenance  bool
	CopyAttachments  bool
	CopyCustomFields bool
	CopyPrefix       string
}

// Duplicate crea una copia sin persistir: ID nuevo, Asset ID sin asignar,
// import_ref vacío y nombre con el prefijo indicado. Mantenimientos y
// adjuntos los copia el caso de uso según opts.
func (e *Entity) Duplicate(opts DuplicateOptions) Entity {
	c := *e
	c.ID = vo.NewID()
	c.AssetID = 0
	c.ImportRef = ""
	c.Name = opts.CopyPrefix + e.Name
	c.CreatedAt, c.UpdatedAt = time.Time{}, time.Time{}
	if e.ParentID != nil {
		p := *e.ParentID
		c.ParentID = &p
	}
	if e.LocationID != nil {
		l := *e.LocationID
		c.LocationID = &l
	}
	c.Fields = nil
	if opts.CopyCustomFields {
		c.Fields = make([]Field, len(e.Fields))
		for i, f := range e.Fields {
			c.Fields[i] = f.Clone()
		}
	}
	return c
}

// CountsTowardValue indica si la entidad suma al valor total (no vendida y
// no archivada).
func (e *Entity) CountsTowardValue() bool { return !e.Archived && !e.Sale.IsSold() }
