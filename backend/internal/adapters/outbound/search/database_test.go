package search_test

import (
	"context"
	"errors"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/search"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func TestDatabaseSearch(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		s := search.NewDatabaseSearch(e.db.SQL, e.db.Dialect)
		a, b := newCollection(t, e), newCollection(t, e)

		drill := a.item(t, e, func(x *entity.Entity) { x.Name = "Taladro percutor"; x.Manufacturer = "Bosch" })
		coffee := a.item(t, e, func(x *entity.Entity) { x.Name = "Cafetera"; x.Notes = "Descalcificar en otoño" })
		field := a.item(t, e, func(x *entity.Entity) {
			x.Name = "Router"
			x.Fields = []entity.Field{{ID: vo.NewID(), Name: "Ubicación", Type: entity.FieldText, TextValue: "Armario del pasillo"}}
		})
		literal := a.item(t, e, func(x *entity.Entity) { x.Name = "Cable 100%_cobre" })
		foreign := b.item(t, e, func(x *entity.Entity) { x.Name = "Taladro del vecino" })
		tagged := a.item(t, e, func(x *entity.Entity) { x.Name = "Sierra de calar" })
		a.tag(t, e, tagged.ID, "Electrónica")
		b.tag(t, e, foreign.ID, "Jardinería")

		cases := []struct {
			name string
			q    string
			want []vo.ID
		}{
			{"name match", "taladro", []vo.ID{drill.ID}},
			{"accent and case insensitive", "OTONO", []vo.ID{coffee.ID}},
			{"accent in query", "cafetéra", []vo.ID{coffee.ID}},
			{"every term must match", "taladro bosch", []vo.ID{drill.ID}},
			{"terms in different fields", "percutor BOSCH", []vo.ID{drill.ID}},
			{"no match when a term fails", "taladro makita", nil},
			{"custom text field", "pasillo", []vo.ID{field.ID}},
			{"tag name", "electronica", []vo.ID{tagged.ID}},
			{"partial tag name", "ELECTR", []vo.ID{tagged.ID}},
			{"tag and entity terms", "sierra electr", []vo.ID{tagged.ID}},
			{"tags of other collections do not match", "jardin", nil},
			{"percent is literal", "100%", []vo.ID{literal.ID}},
			{"underscore is literal", "%_c", []vo.ID{literal.ID}},
			{"wildcards do not match everything", "%", []vo.ID{literal.ID}},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				got, err := s.Search(ctx, a.tenant, c.q, 100)
				if err != nil {
					t.Fatal(err)
				}
				if len(got) != len(c.want) {
					t.Fatalf("q=%q: got %d ids, want %d", c.q, len(got), len(c.want))
				}
				set := idSet(got)
				for _, id := range c.want {
					if !set[id] {
						t.Fatalf("q=%q: missing %s", c.q, id)
					}
				}
			})
		}

		t.Run("tenant isolation", func(t *testing.T) {
			got, err := s.Search(ctx, a.tenant, "vecino", 100)
			if err != nil {
				t.Fatal(err)
			}
			if idSet(got)[foreign.ID] || len(got) != 0 {
				t.Fatal("search must not return entities of another collection")
			}
		})

		t.Run("limit", func(t *testing.T) {
			got, err := s.Search(ctx, a.tenant, "a", 1)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 {
				t.Fatalf("expected 1 result, got %d", len(got))
			}
		})
	})
}

func TestDatabaseSearchRejectsZeroTenantAndHandlesEmptyText(t *testing.T) {
	e := sqliteEnv(t)
	s := search.NewDatabaseSearch(e.db.SQL, e.db.Dialect)
	if _, err := s.Search(context.Background(), vo.TenantID{}, "x", 10); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("zero tenant must be forbidden, got %v", err)
	}
	got, err := s.Search(context.Background(), vo.MustTenantID(vo.NewID()), "   ", 10)
	if err != nil || len(got) != 0 {
		t.Fatalf("blank text: %v %v", got, err)
	}
	if err := s.IndexGroup(context.Background(), vo.MustTenantID(vo.NewID())); err != nil {
		t.Fatal(err)
	}
}

func TestTermsAreCapped(t *testing.T) {
	if n := len(search.Terms("a b c d e f g h i j k l m")); n != search.MaxTerms {
		t.Fatalf("expected %d terms, got %d", search.MaxTerms, n)
	}
}

func TestValidateHostTLSPolicy(t *testing.T) {
	ok := []string{"https://search.example.com", "http://localhost:7700", "http://127.0.0.1:7700", "http://10.0.0.5:7700", "http://[fd00::1]:7700"}
	bad := []string{"http://search.example.com", "http://8.8.8.8:7700", "ftp://localhost", "not a url", "http://"}
	for _, h := range ok {
		if err := search.ValidateHost(h); err != nil {
			t.Errorf("%s should be allowed: %v", h, err)
		}
	}
	for _, h := range bad {
		if err := search.ValidateHost(h); err == nil {
			t.Errorf("%s should be rejected", h)
		}
	}
}
