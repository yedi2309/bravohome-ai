package taxonomy_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

var tenant = vo.MustTenantID(vo.NewID())

// chain crea n etiquetas encadenadas t0 <- t1 <- ... (t0 raíz) y devuelve
// los IDs y el mapa hijo -> padre.
func chain(n int) ([]vo.ID, map[vo.ID]vo.ID) {
	ids := make([]vo.ID, n)
	parentOf := map[vo.ID]vo.ID{}
	for i := range ids {
		ids[i] = vo.NewID()
		if i > 0 {
			parentOf[ids[i]] = ids[i-1]
		}
	}
	return ids, parentOf
}

func TestTagValidate(t *testing.T) {
	tag := taxonomy.Tag{ID: vo.NewID(), GroupID: tenant, Name: "Electrónica", Color: "#1B365D", Icon: "mdi:chip"}
	if err := tag.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, color := range []string{"red", "#12345", "#GGGGGG", "1B365D"} {
		tag.Color = color
		if tag.Validate() == nil {
			t.Errorf("color %q must fail", color)
		}
	}
	tag.Color = "#abc"
	self := tag.ID
	tag.ParentID = &self
	if tag.Validate() == nil {
		t.Fatal("self parent must fail")
	}
	if (&taxonomy.Tag{Name: strings.Repeat("x", 256)}).Validate() == nil {
		t.Fatal("long name and missing group")
	}
}

func TestCheckPlacementDepth(t *testing.T) {
	ids, parentOf := chain(5) // profundidades 1..5
	newTag := vo.NewID()

	// La ascendencia empieza por el padre propuesto: ids[3] está a profundidad 4.
	ancestry4 := append([]vo.ID{ids[3]}, taxonomy.Ancestors(ids[3], parentOf)...)
	ancestry5 := append([]vo.ID{ids[4]}, taxonomy.Ancestors(ids[4], parentOf)...)

	if len(ancestry4) != 4 || len(ancestry5) != 5 {
		t.Fatalf("ancestry lengths %d, %d", len(ancestry4), len(ancestry5))
	}
	if err := taxonomy.CheckPlacement(newTag, ancestry4, 1); err != nil {
		t.Fatalf("level 5 is allowed: %v", err)
	}
	if taxonomy.CheckPlacement(newTag, ancestry5, 1) == nil {
		t.Fatal("level 6 must be rejected")
	}
}

func TestCheckPlacementSubtreeHeight(t *testing.T) {
	ids, _ := chain(3)
	moving := vo.NewID()

	// Un subárbol de altura 3 bajo un padre de profundidad 2 llega a 5: válido.
	ok := taxonomy.CheckPlacement(moving, []vo.ID{ids[1], ids[0]}, 3)
	// Bajo un padre de profundidad 3 llegaría a 6: inválido.
	tooDeep := taxonomy.CheckPlacement(moving, []vo.ID{ids[2], ids[1], ids[0]}, 3)

	if ok != nil || tooDeep == nil {
		t.Fatalf("ok=%v tooDeep=%v", ok, tooDeep)
	}
	if taxonomy.CheckPlacement(moving, nil, 0) != nil {
		t.Fatal("root placement with zero height is treated as leaf")
	}
}

func TestCheckPlacementCycle(t *testing.T) {
	ids, parentOf := chain(3)

	// Mover la raíz bajo su nieta.
	ancestry := append([]vo.ID{ids[2]}, taxonomy.Ancestors(ids[2], parentOf)...)
	err := taxonomy.CheckPlacement(ids[0], ancestry, 3)

	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("expected cycle error, got %v", err)
	}
}

func TestAncestorsStopsOnCycle(t *testing.T) {
	a, b := vo.NewID(), vo.NewID()
	parentOf := map[vo.ID]vo.ID{a: b, b: a}

	got := taxonomy.Ancestors(a, parentOf)

	if !slices.Equal(got, []vo.ID{b}) {
		t.Fatalf("got %v", got)
	}
}

func TestSubtreeHeight(t *testing.T) {
	ids, parentOf := chain(4)
	sibling := vo.NewID()
	parentOf[sibling] = ids[0]

	if h := taxonomy.SubtreeHeight(ids[0], parentOf); h != 4 {
		t.Fatalf("root height = %d", h)
	}
	if h := taxonomy.SubtreeHeight(ids[3], parentOf); h != 1 {
		t.Fatalf("leaf height = %d", h)
	}
	a, b := vo.NewID(), vo.NewID()
	if h := taxonomy.SubtreeHeight(a, map[vo.ID]vo.ID{a: b, b: a}); h < 1 {
		t.Fatal("cyclic data must not hang or return 0")
	}
}

func TestWithAncestors(t *testing.T) {
	ids, parentOf := chain(3)
	other := vo.NewID()

	got := taxonomy.WithAncestors([]vo.ID{ids[2], other, ids[1]}, parentOf)

	want := []vo.ID{ids[2], ids[1], ids[0], other}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if len(taxonomy.DefaultTagNames) != 6 {
		t.Fatal("6 default tags")
	}
}

func TestTemplateValidate(t *testing.T) {
	tpl := taxonomy.EntityTemplate{GroupID: tenant, Name: "Electrodoméstico"}
	if err := tpl.Validate(); err != nil {
		t.Fatal(err)
	}
	tpl.DefaultQuantity = -1
	tpl.Fields = []entity.Field{{Name: "", Type: entity.FieldText}}
	if tpl.Validate() == nil {
		t.Fatal("negative quantity and invalid field must fail")
	}
}

func TestTemplateInstantiate(t *testing.T) {
	loc := vo.NewID()
	tpl := taxonomy.EntityTemplate{
		GroupID: tenant, Name: "Electrodoméstico", DefaultName: "Lavadora",
		DefaultQuantity: 1, DefaultManufacturer: "Bosch", DefaultInsured: true,
		IncludeWarrantyFields: true, DefaultLifetimeWarranty: true, DefaultWarrantyDetails: "5 años",
		DefaultLocationID: &loc,
		Fields:            []entity.Field{{ID: vo.NewID(), Name: "Clase energética", Type: entity.FieldText, TextValue: "A"}},
	}
	typeID := vo.NewID()

	e := tpl.Instantiate(typeID, "")
	named := tpl.Instantiate(typeID, "Secadora")

	if e.Name != "Lavadora" || named.Name != "Secadora" {
		t.Fatal("name defaults")
	}
	if e.TypeID != typeID || e.GroupID != tenant || e.Manufacturer != "Bosch" || !e.Insured || e.Quantity != 1 {
		t.Fatalf("defaults not applied: %+v", e)
	}
	if !e.Warranty.Lifetime || e.Warranty.Details != "5 años" {
		t.Fatal("warranty defaults")
	}
	if e.ParentID == nil || *e.ParentID != loc {
		t.Fatal("default location becomes parent")
	}
	if len(e.Fields) != 1 || e.Fields[0].ID == tpl.Fields[0].ID {
		t.Fatal("fields must be cloned")
	}
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	tpl.IncludeWarrantyFields = false
	if tpl.Instantiate(typeID, "").Warranty.Lifetime {
		t.Fatal("warranty fields excluded")
	}
}
