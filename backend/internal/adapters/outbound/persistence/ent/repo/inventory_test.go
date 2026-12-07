package repo_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func TestBootstrapCreatesDefaults(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)

		types, _ := e.r.EntityTypes.List(ctx, f.tenant)
		tags, _ := e.r.Tags.List(ctx, f.tenant)
		isLoc := true
		q, _ := dto.NewEntityQuery(dto.RawEntityQuery{PageSize: 100})
		q.IsLocation = &isLoc
		locs, _, err := e.r.Entities.List(ctx, f.tenant, q, nil)

		if err != nil || len(types) != 2 || len(tags) != 6 || locs.Total != 8 {
			t.Fatalf("types=%d tags=%d locations=%d err=%v", len(types), len(tags), locs.Total, err)
		}
		has, _ := e.r.Groups.HasUserData(ctx, f.tenant)
		if has {
			t.Fatal("una colección recién creada no tiene datos de usuario")
		}
		next, _ := e.r.Entities.NextAssetID(ctx, f.tenant)
		if next != 9 {
			t.Fatalf("las 8 ubicaciones ocupan los Asset ID 1..8; siguiente=%d", next)
		}
	})
}

func TestEntityRoundTrip(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)
		garage := f.location(t, e, "Garaje")
		in := entity.Entity{
			GroupID: f.tenant, TypeID: f.itemType.ID, Name: "Taladro Bosch", Description: "18V",
			ParentID: ptr(garage.ID), Icon: "mdi:drill", ImportRef: "imp-1", Notes: "notas",
			Quantity: 2.5, Insured: true, AssetID: 42, SerialNumber: "SN1", ModelNumber: "GSB 18V",
			Manufacturer: "Bosch",
			Warranty:     entity.Warranty{Lifetime: false, Expires: vo.NewDateOnly(2028, 2, 29), Details: "3 años"},
			Purchase:     entity.Purchase{Date: vo.NewDateOnly(2025, 3, 1), From: "Amazon", Price: 89.90},
			Fields: []entity.Field{
				{Name: "Voltaje", Type: entity.FieldNumber, NumberValue: 18},
				{Name: "Color", Type: entity.FieldText, TextValue: "Azul"},
				{Name: "Revisado", Type: entity.FieldTime, TimeValue: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
			},
		}

		created, err := e.r.Entities.Create(ctx, f.tenant, in)

		if err != nil {
			t.Fatal(err)
		}
		got, err := e.r.Entities.FindByID(ctx, f.tenant, created.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Name != in.Name || got.Quantity != 2.5 || !got.Insured || got.AssetID != 42 ||
			got.Manufacturer != "Bosch" || got.Purchase.Price != 89.90 || got.Purchase.From != "Amazon" ||
			got.Icon != "mdi:drill" || got.Notes != "notas" || got.ImportRef != "imp-1" {
			t.Fatalf("campos distintos: %+v", got)
		}
		if got.Purchase.Date.String() != "2025-03-01" || got.Warranty.Expires.String() != "2028-02-29" || !got.Sale.Date.IsZero() {
			t.Fatalf("fechas: compra=%s garantía=%s", got.Purchase.Date, got.Warranty.Expires)
		}
		if len(got.Fields) != 3 || got.Fields[0].Name != "Color" || got.Fields[2].NumberValue != 18 ||
			!got.Fields[1].TimeValue.Equal(in.Fields[2].TimeValue) {
			t.Fatalf("campos personalizados: %+v", got.Fields)
		}
		if got.ParentID == nil || *got.ParentID != garage.ID || got.CreatedAt.IsZero() {
			t.Fatal("padre o fechas de auditoría")
		}

		// Update sustituye campos y limpia fechas.
		got.Name = "Taladro"
		got.Purchase.Date = vo.DateOnly{}
		got.Sale = entity.Sale{Date: vo.NewDateOnly(2026, 6, 1), To: "Vecino", Price: 40}
		got.Fields = got.Fields[:1]
		got.ParentID = nil
		updated, err := e.r.Entities.Update(ctx, f.tenant, got)
		if err != nil {
			t.Fatal(err)
		}
		if updated.Name != "Taladro" || !updated.Purchase.Date.IsZero() || updated.Sale.To != "Vecino" ||
			len(updated.Fields) != 1 || updated.ParentID != nil {
			t.Fatalf("update: %+v", updated)
		}
		ref, err := e.r.Entities.FindByImportRef(ctx, f.tenant, "imp-1")
		if err != nil || ref.ID != created.ID {
			t.Fatal("FindByImportRef")
		}
		if err := e.r.Entities.Delete(ctx, f.tenant, created.ID); err != nil {
			t.Fatal(err)
		}
		_, err = e.r.Entities.FindByID(ctx, f.tenant, created.ID)
		wantErr(t, err, domain.ErrNotFound)
		wantErr(t, e.r.Entities.Delete(ctx, f.tenant, created.ID), domain.ErrNotFound)
	})
}

func TestHierarchyAncestorsTreeAndOverride(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)
		house := f.location(t, e, "Casa")
		garage := f.newEntity(t, e, "Garaje", true, ptr(house.ID), nil)
		office := f.location(t, e, "Oficina")
		toolbox := f.newEntity(t, e, "Caja de herramientas", false, ptr(garage.ID), nil)
		drill := f.newEntity(t, e, "Taladro", false, ptr(toolbox.ID), nil)
		screwdriver := f.newEntity(t, e, "Destornillador", false, ptr(toolbox.ID), ptr(office.ID))

		anc, err := e.r.Entities.Ancestors(ctx, f.tenant, drill.ID)

		if err != nil || !slices.Equal(anc, []vo.ID{toolbox.ID, garage.ID, house.ID}) {
			t.Fatalf("ancestros = %v, %v", anc, err)
		}
		if err := entity.CheckNoCycle(house.ID, append([]vo.ID{drill.ID}, anc...)); err == nil {
			t.Fatal("mover la casa bajo el taladro crearía un ciclo")
		}

		nodes, err := e.r.Entities.Nodes(ctx, f.tenant, nil)
		if err != nil {
			t.Fatal(err)
		}
		byID := map[vo.ID]entity.Node{}
		for _, n := range nodes {
			byID[n.ID] = n
		}
		lookup := func(id vo.ID) (entity.Node, bool) { n, ok := byID[id]; return n, ok }
		if loc := entity.ResolveLocation(drill.ID, lookup); loc == nil || *loc != garage.ID {
			t.Fatal("el taladro hereda la ubicación de la caja")
		}
		if loc := entity.ResolveLocation(screwdriver.ID, lookup); loc == nil || *loc != office.ID {
			t.Fatal("el override gana")
		}

		tree, err := e.r.Entities.Tree(ctx, f.tenant, true)
		if err != nil {
			t.Fatal(err)
		}
		if path := findPath(tree, screwdriver.ID); !slices.Equal(path, []vo.ID{office.ID, screwdriver.ID}) {
			t.Fatalf("con override cuelga de la oficina: %v", path)
		}
		if path := findPath(tree, drill.ID); !slices.Equal(path, []vo.ID{house.ID, garage.ID, toolbox.ID, drill.ID}) {
			t.Fatalf("ruta del taladro: %v", path)
		}
		locTree, _ := e.r.Entities.Tree(ctx, f.tenant, false)
		if findPath(locTree, toolbox.ID) != nil || findPath(locTree, garage.ID) == nil {
			t.Fatal("sin artículos el árbol solo tiene ubicaciones")
		}

		children, _ := e.r.Entities.Children(ctx, f.tenant, toolbox.ID)
		refs, _ := e.r.Entities.CountReferencingAsLocation(ctx, f.tenant, office.ID)
		if len(children) != 2 || refs != 1 {
			t.Fatalf("hijos=%d referencias=%d", len(children), refs)
		}
		if err := e.r.Entities.ClearLocationOverride(ctx, f.tenant, []vo.ID{screwdriver.ID}); err != nil {
			t.Fatal(err)
		}
		refs, _ = e.r.Entities.CountReferencingAsLocation(ctx, f.tenant, office.ID)
		if refs != 0 {
			t.Fatal("override no eliminado")
		}

		// Borrar un padre deja a los hijos sin padre (SET NULL), sin perderlos.
		if err := e.r.Entities.Delete(ctx, f.tenant, toolbox.ID); err != nil {
			t.Fatal(err)
		}
		orphan, err := e.r.Entities.FindByID(ctx, f.tenant, drill.ID)
		if err != nil || orphan.ParentID != nil {
			t.Fatalf("hijo tras borrar el padre: %+v %v", orphan, err)
		}
	})
}

func findPath(nodes []dto.TreeNode, id vo.ID) []vo.ID {
	for _, n := range nodes {
		if n.ID == id {
			return []vo.ID{id}
		}
		if p := findPath(n.Children, id); p != nil {
			return append([]vo.ID{n.ID}, p...)
		}
	}
	return nil
}

func TestAssetIDsArePerCollection(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		a, b := newFixture(t, e), newFixture(t, e)
		x := a.newEntity(t, e, "A1", false, nil, nil)
		y := b.newEntity(t, e, "B1", false, nil, nil)

		if x.AssetID != 9 || y.AssetID != 9 {
			t.Fatalf("cada colección numera por separado: %s %s", x.AssetID, y.AssetID)
		}
		found, err := e.r.Entities.FindByAssetID(ctx, a.tenant, 9)
		if err != nil || len(found) != 1 || found[0].ID != x.ID {
			t.Fatal("FindByAssetID")
		}
		noAsset := entity.Entity{GroupID: a.tenant, TypeID: a.itemType.ID, Name: "sin asset", Quantity: 1}
		created, _ := e.r.Entities.Create(ctx, a.tenant, noAsset)
		missing, _ := e.r.Entities.EntitiesWithoutAssetID(ctx, a.tenant)
		if !slices.Equal(missing, []vo.ID{created.ID}) {
			t.Fatalf("sin asset: %v", missing)
		}
		if err := e.r.Entities.SetAssetID(ctx, a.tenant, created.ID, 100); err != nil {
			t.Fatal(err)
		}
		next, _ := e.r.Entities.NextAssetID(ctx, a.tenant)
		if next != 101 {
			t.Fatalf("siguiente = %s", next)
		}
	})
}

func TestEntityTypeInUseCannotBeDeleted(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)

		err := e.r.EntityTypes.Delete(ctx, f.tenant, f.locType.ID)

		wantErr(t, err, domain.ErrConflict)
		n, _ := e.r.EntityTypes.CountEntities(ctx, f.tenant, f.locType.ID)
		if n != 8 {
			t.Fatalf("ubicaciones = %d", n)
		}
		spare, err := e.r.EntityTypes.Create(ctx, f.tenant, entity.EntityType{GroupID: f.tenant, Name: "Vehículo"})
		if err != nil {
			t.Fatal(err)
		}
		spare.Name = "Vehículos"
		spare.Icon = "mdi:car"
		if _, err := e.r.EntityTypes.Update(ctx, f.tenant, spare); err != nil {
			t.Fatal(err)
		}
		if err := e.r.EntityTypes.Delete(ctx, f.tenant, spare.ID); err != nil {
			t.Fatal(err)
		}
	})
}

func TestUnitOfWork(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)
		boom := errors.New("boom")
		var created taxonomy.Tag

		err := e.r.UoW.WithinTx(ctx, func(ctx context.Context) error {
			var err error
			created, err = e.r.Tags.Create(ctx, f.tenant, taxonomy.Tag{GroupID: f.tenant, Name: "Temporal"})
			if err != nil {
				return err
			}
			// Una llamada anidada participa en la misma transacción.
			return e.r.UoW.WithinTx(ctx, func(context.Context) error { return boom })
		})

		wantErr(t, err, boom)
		_, err = e.r.Tags.FindByID(ctx, f.tenant, created.ID)
		wantErr(t, err, domain.ErrNotFound)

		func() {
			defer func() { _ = recover() }()
			_ = e.r.UoW.WithinTx(ctx, func(ctx context.Context) error {
				_, _ = e.r.Tags.Create(ctx, f.tenant, taxonomy.Tag{GroupID: f.tenant, Name: "Pánico"})
				panic("boom")
			})
		}()
		tags, _ := e.r.Tags.List(ctx, f.tenant)
		if slices.ContainsFunc(tags, func(t taxonomy.Tag) bool { return t.Name == "Pánico" }) {
			t.Fatal("un pánico debe revertir la transacción")
		}

		err = e.r.UoW.WithinTx(ctx, func(ctx context.Context) error {
			_, err := e.r.Tags.Create(ctx, f.tenant, taxonomy.Tag{GroupID: f.tenant, Name: "Confirmada"})
			return err
		})
		tags, _ = e.r.Tags.List(ctx, f.tenant)
		if err != nil || !slices.ContainsFunc(tags, func(t taxonomy.Tag) bool { return t.Name == "Confirmada" }) {
			t.Fatal("commit")
		}
	})
}

func TestListFiltersOrderingAndTotals(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)
		red, _ := e.r.Tags.Create(ctx, f.tenant, taxonomy.Tag{GroupID: f.tenant, Name: "Rojo"})
		big, _ := e.r.Tags.Create(ctx, f.tenant, taxonomy.Tag{GroupID: f.tenant, Name: "Grande"})
		shelf := f.location(t, e, "Estantería")
		mk := func(name string, price float64, tags ...vo.ID) entity.Entity {
			x := f.newEntity(t, e, name, false, ptr(shelf.ID), nil)
			x.Purchase.Price = price
			x.Fields = []entity.Field{{Name: "Material", Type: entity.FieldText, TextValue: name + "-mat"}}
			x, err := e.r.Entities.Update(ctx, f.tenant, x)
			if err != nil {
				t.Fatal(err)
			}
			if err := e.r.Entities.SetTags(ctx, f.tenant, x.ID, tags); err != nil {
				t.Fatal(err)
			}
			return x
		}
		apple := mk("Apple", 10, red.ID)
		box := mk("Box", 20, red.ID, big.ID)
		car := mk("Car", 30, big.ID)
		sold := mk("Sold", 1000)
		sold.Sale.To = "alguien"
		if _, err := e.r.Entities.Update(ctx, f.tenant, sold); err != nil {
			t.Fatal(err)
		}
		archived := mk("Zarchived", 5)
		archived.Archived = true
		if _, err := e.r.Entities.Update(ctx, f.tenant, archived); err != nil {
			t.Fatal(err)
		}
		if _, err := e.r.Attachments.Create(ctx, f.tenant, media.Attachment{
			EntityID: ptr(car.ID), Type: media.TypePhoto, Path: "p", MimeType: "image/png",
		}); err != nil {
			t.Fatal(err)
		}
		isItem := false
		run := func(raw dto.RawEntityQuery, mutate func(*dto.EntityQuery)) ([]string, float64) {
			t.Helper()
			raw.PageSize = 50
			q, err := dto.NewEntityQuery(raw)
			if err != nil {
				t.Fatal(err)
			}
			q.IsLocation = &isItem
			if mutate != nil {
				mutate(&q)
			}
			page, total, err := e.r.Entities.List(ctx, f.tenant, q, nil)
			if err != nil {
				t.Fatal(err)
			}
			names := make([]string, len(page.Items))
			for i, x := range page.Items {
				names[i] = x.Name
			}
			return names, total
		}

		cases := []struct {
			name  string
			raw   dto.RawEntityQuery
			mut   func(*dto.EntityQuery)
			want  []string
			total float64
		}{
			{"todos excepto archivados", dto.RawEntityQuery{}, nil, []string{"Apple", "Box", "Car", "Sold"}, 60},
			{"incluye archivados", dto.RawEntityQuery{IncludeArchived: true}, nil, []string{"Apple", "Box", "Car", "Sold", "Zarchived"}, 60},
			{"alguna etiqueta", dto.RawEntityQuery{TagIDs: []vo.ID{red.ID, big.ID}}, nil, []string{"Apple", "Box", "Car"}, 60},
			{"todas las etiquetas", dto.RawEntityQuery{TagIDs: []vo.ID{red.ID, big.ID}, MatchAllTags: true}, nil, []string{"Box"}, 20},
			{"negar etiqueta", dto.RawEntityQuery{TagIDs: []vo.ID{red.ID}, NegateTags: true}, nil, []string{"Car", "Sold"}, 30},
			{"con foto", dto.RawEntityQuery{OnlyWithPhoto: true}, nil, []string{"Car"}, 30},
			{"sin foto", dto.RawEntityQuery{OnlyWithoutPhoto: true}, nil, []string{"Apple", "Box", "Sold"}, 30},
			{"campo personalizado", dto.RawEntityQuery{Fields: []string{"Material=Box-mat"}}, nil, []string{"Box"}, 20},
			{"orden por asset desc", dto.RawEntityQuery{OrderBy: "assetId", OrderDirection: "desc"}, nil, []string{"Sold", "Car", "Box", "Apple"}, 60},
			{"por padre", dto.RawEntityQuery{ParentIDs: []vo.ID{shelf.ID}}, nil, []string{"Apple", "Box", "Car", "Sold"}, 60},
			{"por asset", dto.RawEntityQuery{Q: "#" + box.AssetID.String()}, nil, []string{"Box"}, 20},
		}
		for _, c := range cases {
			got, total := run(c.raw, c.mut)
			if !slices.Equal(got, c.want) || total != c.total {
				t.Errorf("%s: %v (total %.0f), se esperaba %v (total %.0f)", c.name, got, total, c.want, c.total)
			}
		}

		q, _ := dto.NewEntityQuery(dto.RawEntityQuery{PageSize: 2, Page: 2})
		q.IsLocation = &isItem
		page, _, _ := e.r.Entities.List(ctx, f.tenant, q, nil)
		if page.Total != 4 || len(page.Items) != 2 || page.Items[0].Name != "Car" {
			t.Fatalf("paginación: total=%d items=%d", page.Total, len(page.Items))
		}
		restricted, _, _ := e.r.Entities.List(ctx, f.tenant, q, []vo.ID{apple.ID})
		if restricted.Total != 1 {
			t.Fatal("restrictTo")
		}

		names, _ := e.r.Entities.FieldNames(ctx, f.tenant)
		values, _ := e.r.Entities.FieldValues(ctx, f.tenant, "Material")
		if !slices.Equal(names, []string{"Material"}) || len(values) != 5 {
			t.Fatalf("campos=%v valores=%v", names, values)
		}
		tagIDs, _ := e.r.Entities.TagIDs(ctx, f.tenant, box.ID)
		counts, _ := e.r.Tags.CountEntities(ctx, f.tenant)
		if len(tagIDs) != 2 || counts[red.ID] != 2 || counts[big.ID] != 2 {
			t.Fatalf("etiquetas=%v recuentos=%v", tagIDs, counts)
		}
		has, _ := e.r.Groups.HasUserData(ctx, f.tenant)
		if !has {
			t.Fatal("ya hay artículos")
		}
	})
}

func TestWipeInventory(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)
		loc := f.location(t, e, "Sótano")
		item := f.newEntity(t, e, "Bici", false, ptr(loc.ID), nil)
		_, _ = e.r.Maintenance.Create(ctx, f.tenant, maintenance.Entry{EntityID: item.ID, Name: "Engrasar", Date: vo.NewDateOnly(2026, 1, 1)})
		_, _ = e.r.Maintenance.Create(ctx, f.tenant, maintenance.Entry{EntityID: loc.ID, Name: "Revisar humedad", Date: vo.NewDateOnly(2026, 1, 1)})

		n, err := e.r.Entities.WipeInventory(ctx, f.tenant, dto.WipeOptions{WipeMaintenance: true})

		if err != nil || n != 1 {
			t.Fatalf("borrados=%d err=%v", n, err)
		}
		if _, err := e.r.Entities.FindByID(ctx, f.tenant, loc.ID); err != nil {
			t.Fatal("las ubicaciones se conservan")
		}
		entries, _ := e.r.Maintenance.List(ctx, f.tenant, maintenance.FilterBoth)
		tags, _ := e.r.Tags.List(ctx, f.tenant)
		if len(entries) != 0 || len(tags) != 6 {
			t.Fatalf("mantenimientos=%d etiquetas=%d", len(entries), len(tags))
		}

		n, err = e.r.Entities.WipeInventory(ctx, f.tenant, dto.WipeOptions{WipeLocations: true, WipeTags: true})
		tags, _ = e.r.Tags.List(ctx, f.tenant)
		if err != nil || n != 9 || len(tags) != 0 {
			t.Fatalf("borrado total: n=%d etiquetas=%d err=%v", n, len(tags), err)
		}
	})
}

func TestDeleteGroupCascades(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)
		_ = seedVictim(t, e, f)
		owner := f.owner
		owner.DefaultGroupID = ptr(f.tenant.ID())
		if _, err := e.r.Users.Update(ctx, owner); err != nil {
			t.Fatal(err)
		}

		err := e.r.Groups.Delete(ctx, f.tenant)

		if err != nil {
			t.Fatalf("borrar la colección debe borrar en cascada tipos y entidades: %v", err)
		}
		_, err = e.r.Groups.Get(ctx, f.tenant)
		wantErr(t, err, domain.ErrNotFound)
		u, _ := e.r.Users.FindByID(ctx, owner.ID)
		if u.DefaultGroupID != nil {
			t.Fatal("la colección por defecto debe limpiarse")
		}
		var remaining int
		if err := e.db.SQL.QueryRow("SELECT COUNT(*) FROM entities").Scan(&remaining); err != nil || remaining != 0 {
			t.Fatalf("entidades huérfanas: %d %v", remaining, err)
		}
	})
}
