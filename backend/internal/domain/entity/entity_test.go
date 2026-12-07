package entity_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

var tenant = vo.MustTenantID(vo.NewID())

func validEntity() entity.Entity {
	return entity.Entity{
		ID:       vo.NewID(),
		GroupID:  tenant,
		TypeID:   vo.NewID(),
		Name:     "Taladro",
		Quantity: 1,
	}
}

func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError, got %v", err)
	}
	return ve.Fields
}

func TestEntityValidateOK(t *testing.T) {
	e := validEntity()
	e.Purchase = entity.Purchase{Date: vo.NewDateOnly(2024, 1, 1), Price: 89.9, From: "Amazon"}
	e.Sale = entity.Sale{Date: vo.NewDateOnly(2024, 6, 1), Price: 50}
	e.Fields = []entity.Field{{Name: "Voltaje", Type: entity.FieldNumber, NumberValue: 18}}

	if err := e.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEntityValidateRejects(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*entity.Entity)
		field  string
	}{
		{"missing group", func(e *entity.Entity) { e.GroupID = vo.TenantID{} }, "groupId"},
		{"missing type", func(e *entity.Entity) { e.TypeID = vo.NilID }, "entityTypeId"},
		{"blank name", func(e *entity.Entity) { e.Name = "   " }, "name"},
		{"long name", func(e *entity.Entity) { e.Name = strings.Repeat("x", 256) }, "name"},
		{"long description", func(e *entity.Entity) { e.Description = strings.Repeat("x", 1001) }, "description"},
		{"negative quantity", func(e *entity.Entity) { e.Quantity = -1 }, "quantity"},
		{"negative price", func(e *entity.Entity) { e.Purchase.Price = -0.01 }, "purchasePrice"},
		{"negative sold price", func(e *entity.Entity) { e.Sale.Price = -1 }, "soldPrice"},
		{"negative asset", func(e *entity.Entity) { e.AssetID = -1 }, "assetId"},
		{"self parent", func(e *entity.Entity) { id := e.ID; e.ParentID = &id }, "parentId"},
		{"override without parent", func(e *entity.Entity) { l := vo.NewID(); e.LocationID = &l }, "locationId"},
		{"self location", func(e *entity.Entity) {
			p, id := vo.NewID(), e.ID
			e.ParentID, e.LocationID = &p, &id
		}, "locationId"},
		{"sold before purchase", func(e *entity.Entity) {
			e.Purchase.Date = vo.NewDateOnly(2024, 6, 1)
			e.Sale.Date = vo.NewDateOnly(2024, 1, 1)
		}, "soldDate"},
		{"invalid field", func(e *entity.Entity) {
			e.Fields = []entity.Field{{Name: "x", Type: "color"}}
		}, "fields.0.type"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := validEntity()
			c.mutate(&e)

			fields := fieldsOf(t, e.Validate())

			if _, ok := fields[c.field]; !ok {
				t.Fatalf("expected error on %q, got %v", c.field, fields)
			}
		})
	}
}

func TestDuplicate(t *testing.T) {
	parent, loc := vo.NewID(), vo.NewID()
	src := validEntity()
	src.AssetID, src.ImportRef = 7, "ref-1"
	src.ParentID, src.LocationID = &parent, &loc
	src.Fields = []entity.Field{{ID: vo.NewID(), Name: "Color", Type: entity.FieldText, TextValue: "rojo"}}

	withFields := src.Duplicate(entity.DuplicateOptions{CopyCustomFields: true, CopyPrefix: "Copia de "})
	without := src.Duplicate(entity.DuplicateOptions{})

	if withFields.ID == src.ID || withFields.AssetID != 0 || withFields.ImportRef != "" {
		t.Fatal("duplicate must get a new identity")
	}
	if withFields.Name != "Copia de Taladro" {
		t.Fatalf("prefix: %q", withFields.Name)
	}
	if len(withFields.Fields) != 1 || withFields.Fields[0].ID == src.Fields[0].ID || withFields.Fields[0].TextValue != "rojo" {
		t.Fatal("fields must be cloned with new IDs")
	}
	if len(without.Fields) != 0 {
		t.Fatal("fields must not be copied")
	}
	*withFields.ParentID = vo.NewID()
	if *src.ParentID != parent {
		t.Fatal("duplicate must not alias parent pointer")
	}
}

func TestCountsTowardValue(t *testing.T) {
	e := validEntity()
	if !e.CountsTowardValue() {
		t.Fatal("active item counts")
	}
	e.Sale.To = "Vecino"
	if e.CountsTowardValue() {
		t.Fatal("sold item does not count")
	}
	e = validEntity()
	e.Archived = true
	if e.CountsTowardValue() {
		t.Fatal("archived item does not count")
	}
}

func TestEntityType(t *testing.T) {
	et := entity.EntityType{ID: vo.NewID(), GroupID: tenant, Name: "Item"}
	if err := et.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, ok := fieldsOf(t, (&entity.EntityType{}).Validate())["name"]; !ok {
		t.Fatal("name required")
	}
	if !errors.Is(et.CanDelete(3), domain.ErrConflict) || et.CanDelete(0) != nil {
		t.Fatal("Restrict rule")
	}
}

func TestDefaultEntityTypes(t *testing.T) {
	types := entity.DefaultEntityTypes(tenant)

	if len(types) != 2 || types[0].IsLocation || !types[1].IsLocation {
		t.Fatalf("expected Item and Location, got %+v", types)
	}
	if len(entity.DefaultLocationNames) != 8 {
		t.Fatal("8 default locations")
	}
}

func TestFieldTypeAndClone(t *testing.T) {
	for _, ft := range []entity.FieldType{entity.FieldText, entity.FieldNumber, entity.FieldBoolean, entity.FieldTime} {
		if !ft.Valid() {
			t.Errorf("%s should be valid", ft)
		}
	}
	f := entity.Field{ID: vo.NewID(), Name: "a", Type: entity.FieldText}
	if f.Clone().ID == f.ID {
		t.Fatal("clone must change ID")
	}
}
