package taxonomy

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// EntityTemplate guarda valores por defecto para crear artículos parecidos.
type EntityTemplate struct {
	ID                      vo.ID
	GroupID                 vo.TenantID
	Name                    string
	Description             string
	Notes                   string
	DefaultQuantity         float64
	DefaultInsured          bool
	DefaultName             string
	DefaultDescription      string
	DefaultManufacturer     string
	DefaultModelNumber      string
	DefaultLifetimeWarranty bool
	DefaultWarrantyDetails  string
	IncludeWarrantyFields   bool
	IncludePurchaseFields   bool
	IncludeSoldFields       bool
	DefaultTagIDs           []vo.ID
	DefaultLocationID       *vo.ID
	Fields                  []entity.Field
}

// Validate comprueba la plantilla.
func (t *EntityTemplate) Validate() error {
	var v domain.Validator
	v.Check(!t.GroupID.IsZero(), "groupId", "is required")
	v.Check(strings.TrimSpace(t.Name) != "", "name", "is required")
	v.Check(utf8.RuneCountInString(t.Name) <= entity.MaxNameLength, "name", "is too long")
	v.Check(utf8.RuneCountInString(t.Description) <= entity.MaxDescriptionLength, "description", "is too long")
	v.Check(utf8.RuneCountInString(t.DefaultName) <= entity.MaxNameLength, "defaultName", "is too long")
	v.Check(utf8.RuneCountInString(t.DefaultDescription) <= entity.MaxDescriptionLength, "defaultDescription", "is too long")
	v.Check(t.DefaultQuantity >= 0, "defaultQuantity", "must be zero or positive")
	for i, f := range t.Fields {
		v.Merge("fields."+strconv.Itoa(i), f.Validate())
	}
	return v.Err()
}

// Instantiate crea un borrador de entidad con los valores de la plantilla.
// name sustituye a DefaultName si no está vacío. El caso de uso asigna padre,
// etiquetas y Asset ID, y valida el resultado.
func (t *EntityTemplate) Instantiate(typeID vo.ID, name string) entity.Entity {
	if strings.TrimSpace(name) == "" {
		name = t.DefaultName
	}
	e := entity.Entity{
		ID:           vo.NewID(),
		GroupID:      t.GroupID,
		TypeID:       typeID,
		Name:         name,
		Description:  t.DefaultDescription,
		Quantity:     t.DefaultQuantity,
		Insured:      t.DefaultInsured,
		Manufacturer: t.DefaultManufacturer,
		ModelNumber:  t.DefaultModelNumber,
	}
	if t.IncludeWarrantyFields {
		e.Warranty.Lifetime = t.DefaultLifetimeWarranty
		e.Warranty.Details = t.DefaultWarrantyDetails
	}
	if t.DefaultLocationID != nil {
		loc := *t.DefaultLocationID
		e.ParentID = &loc
	}
	e.Fields = make([]entity.Field, len(t.Fields))
	for i, f := range t.Fields {
		e.Fields[i] = f.Clone()
	}
	return e
}
