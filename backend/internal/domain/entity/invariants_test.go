package entity_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// house construye una jerarquía de ejemplo:
//
//	garage (ubicación)
//	└── toolbox (artículo)
//	    ├── drill (artículo)
//	    └── screwdriver (artículo, override -> office)
//	office (ubicación)
//	└── shelf (ubicación)
type house struct {
	garage, office, shelf, toolbox, drill, screwdriver vo.ID
	nodes                                              map[vo.ID]entity.Node
}

func newHouse() house {
	h := house{
		garage: vo.NewID(), office: vo.NewID(), shelf: vo.NewID(),
		toolbox: vo.NewID(), drill: vo.NewID(), screwdriver: vo.NewID(),
	}
	h.nodes = map[vo.ID]entity.Node{
		h.garage:      {ID: h.garage, IsLocation: true},
		h.office:      {ID: h.office, IsLocation: true},
		h.shelf:       {ID: h.shelf, ParentID: &h.office, IsLocation: true},
		h.toolbox:     {ID: h.toolbox, ParentID: &h.garage},
		h.drill:       {ID: h.drill, ParentID: &h.toolbox},
		h.screwdriver: {ID: h.screwdriver, ParentID: &h.toolbox, LocationID: &h.office},
	}
	return h
}

func (h house) lookup(id vo.ID) (entity.Node, bool) {
	n, ok := h.nodes[id]
	return n, ok
}

func (h house) node(id vo.ID) *entity.Node {
	n := h.nodes[id]
	return &n
}

func TestCheckPlacement(t *testing.T) {
	h := newHouse()
	self := vo.NewID()
	cases := []struct {
		name             string
		parent, location *entity.Node
		wantField        string
	}{
		{"no parent, no override", nil, nil, ""},
		{"parent location, no override", h.node(h.garage), nil, ""},
		{"parent item with override to location", h.node(h.toolbox), h.node(h.office), ""},
		{"override without parent", nil, h.node(h.office), "locationId"},
		{"override with location parent", h.node(h.garage), h.node(h.office), "locationId"},
		{"override to an item", h.node(h.toolbox), h.node(h.drill), "locationId"},
		{"self parent", &entity.Node{ID: self}, nil, "parentId"},
		{"self override", h.node(h.toolbox), &entity.Node{ID: self, IsLocation: true}, "locationId"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := entity.CheckPlacement(self, c.parent, c.location)

			if c.wantField == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if _, ok := fieldsOf(t, err)[c.wantField]; !ok {
				t.Fatalf("expected error on %s, got %v", c.wantField, err)
			}
		})
	}
}

func TestCheckNoCycle(t *testing.T) {
	a, b, c := vo.NewID(), vo.NewID(), vo.NewID()

	// Mover a bajo c, cuyos ancestros son c -> b -> a: ciclo.
	err := entity.CheckNoCycle(a, []vo.ID{c, b, a})
	ok := entity.CheckNoCycle(a, []vo.ID{c, b})

	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected cycle error, got %v", err)
	}
	if ok != nil {
		t.Fatalf("unexpected error: %v", ok)
	}
}

func TestResolveLocation(t *testing.T) {
	h := newHouse()
	cases := []struct {
		name string
		id   vo.ID
		want *vo.ID
	}{
		{"root location has none", h.garage, nil},
		{"item in location", h.toolbox, &h.garage},
		{"item inside item inherits", h.drill, &h.garage},
		{"override wins", h.screwdriver, &h.office},
		{"nested location reports parent", h.shelf, &h.office},
		{"unknown id", vo.NewID(), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := entity.ResolveLocation(c.id, h.lookup)

			if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestResolveLocationToleratesCycles(t *testing.T) {
	a, b := vo.NewID(), vo.NewID()
	nodes := map[vo.ID]entity.Node{
		a: {ID: a, ParentID: &b},
		b: {ID: b, ParentID: &a},
	}

	got := entity.ResolveLocation(a, func(id vo.ID) (entity.Node, bool) { n, ok := nodes[id]; return n, ok })

	if got != nil {
		t.Fatal("cycle must resolve to nil")
	}
}

func TestResolveLocationMissingParent(t *testing.T) {
	orphan, ghost := vo.NewID(), vo.NewID()
	nodes := map[vo.ID]entity.Node{orphan: {ID: orphan, ParentID: &ghost}}

	if entity.ResolveLocation(orphan, func(id vo.ID) (entity.Node, bool) { n, ok := nodes[id]; return n, ok }) != nil {
		t.Fatal("missing parent resolves to nil")
	}
}

func TestPath(t *testing.T) {
	h := newHouse()

	path, err := entity.Path(h.drill, h.lookup)

	if err != nil || !slices.Equal(path, []vo.ID{h.garage, h.toolbox, h.drill}) {
		t.Fatalf("path = %v, %v", path, err)
	}
	if _, err := entity.Path(vo.NewID(), h.lookup); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("unknown entity must be ErrNotFound")
	}
}

func TestPathDetectsCycle(t *testing.T) {
	a, b := vo.NewID(), vo.NewID()
	nodes := map[vo.ID]entity.Node{a: {ID: a, ParentID: &b}, b: {ID: b, ParentID: &a}}

	_, err := entity.Path(a, func(id vo.ID) (entity.Node, bool) { n, ok := nodes[id]; return n, ok })

	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected cycle error, got %v", err)
	}
}

func TestPathStopsAtMissingParent(t *testing.T) {
	a, ghost := vo.NewID(), vo.NewID()
	nodes := map[vo.ID]entity.Node{a: {ID: a, ParentID: &ghost}}

	path, err := entity.Path(a, func(id vo.ID) (entity.Node, bool) { n, ok := nodes[id]; return n, ok })

	if err != nil || len(path) != 1 {
		t.Fatalf("path = %v, %v", path, err)
	}
}

func TestChildrenToClear(t *testing.T) {
	h := newHouse()
	parent := entity.Entity{ID: h.toolbox, SyncChildEntityLocations: true}
	children := []entity.Node{h.nodes[h.drill], h.nodes[h.screwdriver], h.nodes[h.shelf]}

	got := entity.ChildrenToClear(&parent, children)
	parent.SyncChildEntityLocations = false
	none := entity.ChildrenToClear(&parent, children)

	if !slices.Equal(got, []vo.ID{h.screwdriver}) {
		t.Fatalf("expected only the overridden child, got %v", got)
	}
	if none != nil {
		t.Fatal("sync disabled clears nothing")
	}
}

func TestCheckTypeChange(t *testing.T) {
	loc := vo.NewID()
	item := validEntity()

	if entity.CheckTypeChange(&item, false, 2) == nil {
		t.Fatal("location in use cannot become an item")
	}
	item.ParentID, item.LocationID = &loc, &loc
	if entity.CheckTypeChange(&item, true, 0) == nil {
		t.Fatal("item with override cannot become a location")
	}
	item.LocationID = nil
	if err := entity.CheckTypeChange(&item, true, 0); err != nil {
		t.Fatal(err)
	}
}
