//go:build meilisearch

// Tests contra un Meilisearch real (task go:test:meilisearch). Variables:
// BRAVOHOME_TEST_MEILISEARCH_HOST (por defecto http://127.0.0.1:7700) y
// BRAVOHOME_TEST_MEILISEARCH_KEY (master key del contenedor).
package search_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/pubsub"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/search"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func meili(t *testing.T, e *env, bus out.EventPublisher, debounce time.Duration) *search.MeilisearchAdapter {
	t.Helper()
	host := os.Getenv("BRAVOHOME_TEST_MEILISEARCH_HOST")
	if host == "" {
		host = "http://127.0.0.1:7700"
	}
	index := "bh_test_" + strings.ReplaceAll(vo.NewID().String(), "-", "")[:12]
	a, err := search.NewMeilisearch(search.MeilisearchOptions{
		Host: host, APIKey: os.Getenv("BRAVOHOME_TEST_MEILISEARCH_KEY"), Index: index,
		MaxHits: 100, Debounce: debounce,
	}, e.r.Entities, e.r.Tags, bus, zerolog.Nop())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a
}

func search1(t *testing.T, a *search.MeilisearchAdapter, tenant vo.TenantID, q string) map[vo.ID]bool {
	t.Helper()
	ids, err := a.Search(context.Background(), tenant, q, 100)
	if err != nil {
		t.Fatalf("search %q: %v", q, err)
	}
	return idSet(ids)
}

func TestMeilisearchIndexSearchAndIsolation(t *testing.T) {
	// Arrange
	e := sqliteEnv(t)
	a := meili(t, e, nil, time.Second)
	ca, cb := newCollection(t, e), newCollection(t, e)
	drill := ca.item(t, e, func(x *entity.Entity) { x.Name = "Taladro percutor"; x.Manufacturer = "Bosch" })
	router := ca.item(t, e, func(x *entity.Entity) {
		x.Name = "Router"
		x.Fields = []entity.Field{{ID: vo.NewID(), Name: "Sitio", Type: entity.FieldText, TextValue: "Armario del pasillo"}}
	})
	foreign := cb.item(t, e, func(x *entity.Entity) { x.Name = "Taladro del vecino" })
	saw := ca.item(t, e, func(x *entity.Entity) { x.Name = "Sierra de calar" })
	ca.tag(t, e, saw.ID, "Electrónica")
	cb.tag(t, e, foreign.ID, "Jardinería")

	// Act + Assert: la primera búsqueda indexa la colección.
	if got := search1(t, a, ca.tenant, "taladro"); !got[drill.ID] || got[foreign.ID] {
		t.Fatalf("A must find its drill and never B's: %v", got)
	}
	if got := search1(t, a, ca.tenant, "taladr"); !got[drill.ID] {
		t.Fatal("prefix search should match")
	}
	if got := search1(t, a, ca.tenant, "pasillo"); !got[router.ID] {
		t.Fatal("custom text fields must be searchable")
	}
	if got := search1(t, a, ca.tenant, "electronica"); !got[saw.ID] {
		t.Fatal("tag names must be searchable")
	}
	if got := search1(t, a, ca.tenant, "jardineria"); got[foreign.ID] {
		t.Fatal("tags of another collection must never match")
	}
	if got := search1(t, a, cb.tenant, "taladro"); !got[foreign.ID] || got[drill.ID] {
		t.Fatalf("B must only see its own entity: %v", got)
	}
}

func TestMeilisearchReindexPrunesDeleted(t *testing.T) {
	e := sqliteEnv(t)
	ctx := context.Background()
	a := meili(t, e, nil, time.Second)
	c := newCollection(t, e)
	gone := c.item(t, e, func(x *entity.Entity) { x.Name = "Lámpara vieja" })
	if got := search1(t, a, c.tenant, "lampara"); !got[gone.ID] {
		t.Fatal("expected the lamp before deleting it")
	}

	if err := e.r.Entities.Delete(ctx, c.tenant, gone.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.IndexGroup(ctx, c.tenant); err != nil {
		t.Fatal(err)
	}

	if got := search1(t, a, c.tenant, "lampara"); got[gone.ID] {
		t.Fatal("deleted entity must be pruned from the index")
	}
}

func TestMeilisearchDebouncedReindexOnMutation(t *testing.T) {
	// Arrange
	e := sqliteEnv(t)
	bus := pubsub.NewEventBus(zerolog.Nop())
	t.Cleanup(bus.Close)
	a := meili(t, e, bus, 300*time.Millisecond)
	c := newCollection(t, e)
	_ = search1(t, a, c.tenant, "nada") // indexado inicial
	added := c.item(t, e, func(x *entity.Entity) { x.Name = "Aspiradora robot" })

	// Act: varias mutaciones seguidas se agrupan en un solo reindexado.
	for range 5 {
		bus.Publish(out.Event{Topic: out.TopicEntityMutation, Tenant: c.tenant})
	}

	// Assert
	deadline := time.Now().Add(10 * time.Second)
	for !search1(t, a, c.tenant, "aspiradora")[added.ID] {
		if time.Now().After(deadline) {
			t.Fatal("entity not indexed after the debounce")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if a.Pending() != 0 {
		t.Fatalf("expected no pending reindex, got %d", a.Pending())
	}
}
