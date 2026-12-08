package repo_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

const hashX = "1111111111111111111111111111111111111111111111111111111111111111"
const hashY = "2222222222222222222222222222222222222222222222222222222222222222"

// TestSnapshotDumpRestoreRoundTrip vuelca una colección con todas las tablas
// y relaciones circulares, la remapea y la restaura en otra colección.
func TestSnapshotDumpRestoreRoundTrip(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		a, b := newFixture(t, e), newFixture(t, e)
		garage := a.location(t, e, "Garaje")
		drill := a.newEntity(t, e, "Taladro", false, ptr(garage.ID), nil)
		battery := a.newEntity(t, e, "Batería", false, ptr(drill.ID), ptr(garage.ID))
		drill.Fields = []entity.Field{{ID: vo.NewID(), Name: "Voltaje", Type: entity.FieldText, TextValue: "18V"}}
		if _, err := e.r.Entities.Update(ctx, a.tenant, drill); err != nil {
			t.Fatal(err)
		}
		parent, _ := e.r.Tags.Create(ctx, a.tenant, taxonomy.Tag{GroupID: a.tenant, Name: "Herramientas"})
		child, _ := e.r.Tags.Create(ctx, a.tenant, taxonomy.Tag{GroupID: a.tenant, Name: "Eléctricas", ParentID: ptr(parent.ID)})
		if err := e.r.Entities.SetTags(ctx, a.tenant, drill.ID, []vo.ID{child.ID}); err != nil {
			t.Fatal(err)
		}
		tpl, err := e.r.Templates.Create(ctx, a.tenant, taxonomy.EntityTemplate{
			GroupID: a.tenant, Name: "Herramienta", DefaultLocationID: ptr(garage.ID), DefaultTagIDs: []vo.ID{parent.ID},
			Fields: []entity.Field{{ID: vo.NewID(), Name: "Garantía", Type: entity.FieldText}},
		})
		if err != nil {
			t.Fatal(err)
		}
		it := a.itemType
		it.DefaultTemplateID = &tpl.ID
		if _, err := e.r.EntityTypes.Update(ctx, a.tenant, it); err != nil {
			t.Fatal(err)
		}
		photo, err := e.r.Attachments.Create(ctx, a.tenant, media.Attachment{
			EntityID: ptr(drill.ID), Type: media.TypePhoto, Primary: true, Path: a.tenant.String() + "/documents/" + hashX, MimeType: "image/jpeg",
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := e.r.Attachments.LinkThumbnail(ctx, a.tenant, photo.ID, media.Attachment{
			Type: media.TypeThumbnail, Path: a.tenant.String() + "/documents/" + hashY, MimeType: "image/jpeg",
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.r.Maintenance.Create(ctx, a.tenant, maintenance.Entry{EntityID: battery.ID, Name: "Cargar", Date: vo.NewDateOnly(2025, 6, 1)}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.r.LabelTemplates.Create(ctx, a.tenant, labeling.LabelTemplate{
			GroupID: a.tenant, OwnerID: a.owner.ID, Name: "Etiqueta", Width: 50, Height: 25, OutputFormat: labeling.FormatPDF, DPI: 203,
			CanvasData: []byte(`{"objects":[]}`), SheetLayout: &labeling.SheetLayout{PageSize: labeling.PageA4, Columns: 2, Rows: 5},
		}); err != nil {
			t.Fatal(err)
		}

		snap, err := e.r.Snapshots.Dump(ctx, a.tenant)
		if err != nil {
			t.Fatal(err)
		}
		c := snap.Counts()
		// 2 tipos, 8 ubicaciones por defecto + Garaje, 2 artículos, 6 + 2 etiquetas.
		if c["entity_types"] != 2 || c["entities"] != 11 || c["tags"] != 8 || c["entity_fields"] != 1 || c["tag_entities"] != 1 ||
			c["entity_templates"] != 1 || c["template_fields"] != 1 || c["attachments"] != 2 || c["maintenance_entries"] != 1 || c["label_templates"] != 1 {
			t.Fatalf("counts = %v", c)
		}
		paths, err := e.r.Attachments.Paths(ctx, a.tenant)
		if err != nil || len(paths) != 2 {
			t.Fatalf("Paths = %v %v", paths, err)
		}
		if err := snap.Relativize(a.tenant); err != nil {
			t.Fatal(err)
		}
		remapped, err := snap.Remap(b.tenant, b.owner.ID, vo.NewID)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.r.UoW.WithinTx(ctx, func(ctx context.Context) error {
			return e.r.Snapshots.Restore(ctx, b.tenant, remapped)
		}); err != nil {
			t.Fatal(err)
		}

		// B tiene exactamente los datos de A (el bootstrap de B se sustituye).
		got, err := e.r.Snapshots.Dump(ctx, b.tenant)
		if err != nil {
			t.Fatal(err)
		}
		if !mapsEqual(got.Counts(), c) {
			t.Fatalf("restored counts %v, want %v", got.Counts(), c)
		}
		byName := map[string]entity.Entity{}
		for _, x := range got.Entities {
			byName[x.Name] = x
		}
		gb, gd, gg := byName["Batería"], byName["Taladro"], byName["Garaje"]
		if gb.ParentID == nil || *gb.ParentID != gd.ID || gb.LocationID == nil || *gb.LocationID != gg.ID || gd.AssetID != drill.AssetID {
			t.Fatal("hierarchy, override and asset ids restored")
		}
		var itemType entity.EntityType
		for _, et := range got.EntityTypes {
			if !et.IsLocation {
				itemType = et
			}
		}
		if itemType.DefaultTemplateID == nil || *itemType.DefaultTemplateID != got.Templates[0].ID || *got.Templates[0].DefaultLocationID != gg.ID {
			t.Fatal("circular FK patched in the second pass")
		}
		var orig media.Attachment
		for _, at := range got.Attachments {
			if at.Type == media.TypePhoto {
				orig = at
			}
		}
		if orig.ThumbnailID == nil || orig.Path != b.tenant.String()+"/documents/"+hashX {
			t.Fatalf("attachment restored: %+v", orig)
		}
		if got.LabelTemplates[0].OwnerID != b.owner.ID || got.LabelTemplates[0].SheetLayout == nil {
			t.Fatal("label template owner is the importer")
		}
		// A no cambia.
		again, _ := e.r.Snapshots.Dump(ctx, a.tenant)
		if !mapsEqual(again.Counts(), c) || slices.ContainsFunc(again.Entities, func(x entity.Entity) bool { return x.ID == gd.ID }) {
			t.Fatal("source collection modified")
		}
	})
}

func mapsEqual(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// TestRestoreRefusesCollectionsWithItems: una colección con artículos no se
// sobrescribe (409).
func TestRestoreRefusesCollectionsWithItems(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		b := newFixture(t, e)
		b.newEntity(t, e, "Existente", false, nil, nil)
		err := e.r.UoW.WithinTx(ctx, func(ctx context.Context) error {
			return e.r.Snapshots.Restore(ctx, b.tenant, transfer.Snapshot{})
		})
		if !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("want conflict, got %v", err)
		}
	})
}

// TestDeleteEntityPurgesOrphanThumbnails: al borrar la entidad caen su
// adjunto y su miniatura, y Paths deja de listarlos.
func TestDeleteEntityPurgesOrphanThumbnails(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		a := newFixture(t, e)
		item := a.newEntity(t, e, "Lámpara", false, nil, nil)
		photo, _ := e.r.Attachments.Create(ctx, a.tenant, media.Attachment{
			EntityID: ptr(item.ID), Type: media.TypePhoto, Path: a.tenant.String() + "/documents/" + hashX, MimeType: "image/jpeg",
		})
		_ = e.r.Attachments.LinkThumbnail(ctx, a.tenant, photo.ID, media.Attachment{Type: media.TypeThumbnail, Path: a.tenant.String() + "/documents/" + hashY, MimeType: "image/jpeg"})
		if err := e.r.Entities.Delete(ctx, a.tenant, item.ID); err != nil {
			t.Fatal(err)
		}
		if n, _ := e.r.Attachments.CountByPath(ctx, a.tenant.String()+"/documents/"+hashY); n != 0 {
			t.Fatal("orphan thumbnail left behind")
		}
		if paths, _ := e.r.Attachments.Paths(ctx, a.tenant); len(paths) != 0 {
			t.Fatalf("paths = %v", paths)
		}
	})
}

// TestNormalizeDatesAndAssetIDScan cubre las acciones de mantenimiento.
func TestNormalizeDatesAndAssetIDScan(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		a := newFixture(t, e)
		item := a.newEntity(t, e, "Reloj", false, nil, nil)
		n, err := e.r.Entities.NormalizeDates(ctx, a.tenant)
		if err != nil || n != 0 {
			t.Fatalf("dates are already normalized: %d %v", n, err)
		}
		if err := e.r.Entities.SetAssetID(ctx, a.tenant, item.ID, 0); err != nil {
			t.Fatal(err)
		}
		tenants, err := e.r.Entities.TenantsWithoutAssetID(ctx)
		if err != nil || !slices.Contains(tenants, a.tenant) {
			t.Fatalf("tenants without asset id: %v %v", tenants, err)
		}
	})
}
