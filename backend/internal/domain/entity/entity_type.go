package entity

import (
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// EntityType clasifica entidades. IsLocation decide si sus entidades son
// ubicaciones. Un tipo con entidades no se puede borrar (OnDelete: Restrict).
type EntityType struct {
	ID                vo.ID
	GroupID           vo.TenantID
	Name              string
	Description       string
	IsLocation        bool
	Icon              vo.IconRef
	DefaultTemplateID *vo.ID
}

// Validate comprueba las invariantes del tipo.
func (t EntityType) Validate() error {
	var v domain.Validator
	v.Check(!t.GroupID.IsZero(), "groupId", "is required")
	checkName(&v, "name", t.Name)
	checkLen(&v, "description", t.Description, MaxDescriptionLength)
	return v.Err()
}

// CanDelete aplica la regla Restrict: no se borra un tipo en uso.
func (t EntityType) CanDelete(entitiesUsingType int) error {
	if entitiesUsingType > 0 {
		return domain.ErrConflict
	}
	return nil
}

// Nombres de los tipos creados al inicializar una colección.
const (
	DefaultItemTypeName     = "Item"
	DefaultLocationTypeName = "Location"
)

// DefaultLocationNames son las ubicaciones creadas al inicializar una colección.
var DefaultLocationNames = []string{
	"Living Room", "Garage", "Kitchen", "Bedroom",
	"Bathroom", "Office", "Attic", "Basement",
}

// DefaultEntityTypes devuelve los dos tipos base de una colección nueva.
func DefaultEntityTypes(group vo.TenantID) []EntityType {
	return []EntityType{
		{ID: vo.NewID(), GroupID: group, Name: DefaultItemTypeName, IsLocation: false},
		{ID: vo.NewID(), GroupID: group, Name: DefaultLocationTypeName, IsLocation: true},
	}
}
