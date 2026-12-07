package repo_test

import (
	"context"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func TestAttachmentsAndThumbnails(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)
		item := f.newEntity(t, e, "Cafetera", false, nil, nil)
		photo := func(title string) media.Attachment {
			a, err := e.r.Attachments.Create(ctx, f.tenant, media.Attachment{
				EntityID: ptr(item.ID), Type: media.TypePhoto, Title: title, Path: "g/documents/" + title, MimeType: "image/jpeg",
			})
			if err != nil {
				t.Fatal(err)
			}
			return a
		}
		p1, p2 := photo("p1"), photo("p2")
		manual, _ := e.r.Attachments.Create(ctx, f.tenant, media.Attachment{
			EntityID: ptr(item.ID), Type: media.TypeManual, Path: "g/documents/m", MimeType: "application/pdf",
		})
		if _, err := e.r.Attachments.Create(ctx, f.tenant, media.Attachment{Type: media.TypeThumbnail, Path: "x"}); !isValidation(err) {
			t.Fatal("las miniaturas solo se crean con LinkThumbnail")
		}

		missing, _ := e.r.Attachments.MissingThumbnails(ctx, f.tenant)
		if len(missing) != 2 {
			t.Fatalf("faltan miniaturas de 2 fotos, no del PDF: %d", len(missing))
		}
		thumb := media.Attachment{ID: vo.NewID(), Path: "g/thumbnails/p1", MimeType: "image/webp"}
		if err := e.r.Attachments.LinkThumbnail(ctx, f.tenant, p1.ID, thumb); err != nil {
			t.Fatal(err)
		}
		// Regenerar sustituye la miniatura anterior.
		thumb2 := media.Attachment{ID: vo.NewID(), Path: "g/thumbnails/p1b", MimeType: "image/webp"}
		if err := e.r.Attachments.LinkThumbnail(ctx, f.tenant, p1.ID, thumb2); err != nil {
			t.Fatal(err)
		}
		_, err := e.r.Attachments.FindByID(ctx, f.tenant, item.ID, thumb.ID)
		wantErr(t, err, domain.ErrNotFound)
		th, err := e.r.Attachments.FindByID(ctx, f.tenant, item.ID, thumb2.ID)
		if err != nil || th.Type != media.TypeThumbnail || th.EntityID != nil {
			t.Fatalf("la miniatura se resuelve a través de su original: %+v %v", th, err)
		}
		list, _ := e.r.Attachments.ListByEntity(ctx, f.tenant, item.ID)
		if len(list) != 3 {
			t.Fatalf("ListByEntity no incluye miniaturas: %d", len(list))
		}

		if err := e.r.Attachments.SetPrimary(ctx, f.tenant, item.ID, p2.ID); err != nil {
			t.Fatal(err)
		}
		wantErr(t, e.r.Attachments.SetPrimary(ctx, f.tenant, item.ID, manual.ID), domain.ErrNotFound)
		list, _ = e.r.Attachments.ListByEntity(ctx, f.tenant, item.ID)
		primaries := 0
		for _, a := range list {
			if a.Primary {
				primaries++
				if a.ID != p2.ID {
					t.Fatal("principal equivocada")
				}
			}
		}
		if primaries != 1 {
			t.Fatalf("principales = %d", primaries)
		}
		p1.Title = "Frontal"
		if updated, err := e.r.Attachments.Update(ctx, f.tenant, p1); err != nil || updated.Title != "Frontal" {
			t.Fatal(err)
		}

		if err := e.r.Attachments.Delete(ctx, f.tenant, item.ID, p1.ID); err != nil {
			t.Fatal(err)
		}
		_, err = e.r.Attachments.FindByID(ctx, f.tenant, item.ID, thumb2.ID)
		wantErr(t, err, domain.ErrNotFound)
		n, _ := e.r.Attachments.CountByPath(ctx, "g/documents/p2")
		gone, _ := e.r.Attachments.CountByPath(ctx, "g/thumbnails/p1b")
		if n != 1 || gone != 0 {
			t.Fatalf("referencias de blobs: p2=%d miniatura=%d", n, gone)
		}
		// Borrar la entidad borra sus adjuntos en cascada.
		_ = e.r.Entities.Delete(ctx, f.tenant, item.ID)
		n, _ = e.r.Attachments.CountByPath(ctx, "g/documents/p2")
		if n != 0 {
			t.Fatal("cascada de adjuntos")
		}
	})
}

func TestMaintenanceAndDueOn(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		a, b := newFixture(t, e), newFixture(t, e)
		today := vo.NewDateOnly(2026, 12, 7)
		boiler := a.newEntity(t, e, "Caldera", false, nil, nil)
		car := b.newEntity(t, e, "Coche", false, nil, nil)
		mk := func(f fixture, id vo.ID, name string, date, scheduled vo.DateOnly) maintenance.Entry {
			x, err := e.r.Maintenance.Create(ctx, f.tenant, maintenance.Entry{EntityID: id, Name: name, Date: date, ScheduledDate: scheduled})
			if err != nil {
				t.Fatal(err)
			}
			return x
		}
		due := mk(a, boiler.ID, "Revisión anual", vo.DateOnly{}, today)
		mk(a, boiler.ID, "Purgar", vo.DateOnly{}, today.AddDays(1))
		mk(a, boiler.ID, "Instalación", today.AddDays(-300), vo.DateOnly{})
		mk(b, car.ID, "ITV", vo.DateOnly{}, today)

		dueToday, err := e.r.Maintenance.DueOn(ctx, today)

		if err != nil || len(dueToday) != 2 {
			t.Fatalf("pendientes hoy (todas las colecciones) = %d %v", len(dueToday), err)
		}
		for _, d := range dueToday {
			if d.Entry.ID == due.ID && (d.Tenant != a.tenant || d.EntityName != "Caldera") {
				t.Fatalf("colección o nombre incorrectos: %+v", d)
			}
		}
		scheduled, _ := e.r.Maintenance.ListByEntity(ctx, a.tenant, boiler.ID, maintenance.FilterScheduled)
		completed, _ := e.r.Maintenance.List(ctx, a.tenant, maintenance.FilterCompleted)
		if len(scheduled) != 2 || len(completed) != 1 {
			t.Fatalf("programados=%d completados=%d", len(scheduled), len(completed))
		}
		if err := due.Complete(today); err != nil {
			t.Fatal(err)
		}
		due.Cost = 120
		updated, err := e.r.Maintenance.Update(ctx, a.tenant, due)
		if err != nil || updated.Status() != maintenance.StatusCompleted || updated.Cost != 120 || !updated.Date.Equal(today) {
			t.Fatalf("update: %+v %v", updated, err)
		}
		dueToday, _ = e.r.Maintenance.DueOn(ctx, today)
		if len(dueToday) != 1 {
			t.Fatal("un mantenimiento completado deja de estar pendiente")
		}
		if got, err := e.r.Maintenance.FindByID(ctx, a.tenant, due.ID); err != nil || got.Name != due.Name {
			t.Fatal(err)
		}
		if err := e.r.Maintenance.Delete(ctx, a.tenant, due.ID); err != nil {
			t.Fatal(err)
		}
	})
}

func TestNotifiers(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f, other := newFixture(t, e), newFixture(t, e)
		n, err := e.r.Notifiers.Create(ctx, f.tenant, maintenance.Notifier{
			GroupID: f.tenant, UserID: f.owner.ID, Name: "Discord", URL: "discord://t@c", IsActive: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = e.r.Notifiers.Create(ctx, f.tenant, maintenance.Notifier{
			GroupID: f.tenant, UserID: f.owner.ID, Name: "Apagado", URL: "ntfy://x", IsActive: false,
		})
		mine, _ := e.r.Notifiers.ListByUser(ctx, f.tenant, f.owner.ID)
		active, _ := e.r.Notifiers.ListActive(ctx, f.tenant)
		if len(mine) != 2 || len(active) != 1 {
			t.Fatalf("míos=%d activos=%d", len(mine), len(active))
		}
		// Otro usuario de otra colección no puede tocar el notifier ajeno.
		_, err = e.r.Notifiers.FindByID(ctx, f.tenant, other.owner.ID, n.ID)
		wantErr(t, err, domain.ErrNotFound)
		n.IsActive = false
		if updated, err := e.r.Notifiers.Update(ctx, f.tenant, n); err != nil || updated.IsActive {
			t.Fatal(err)
		}
		wantErr(t, e.r.Notifiers.Delete(ctx, f.tenant, other.owner.ID, n.ID), domain.ErrNotFound)
		if err := e.r.Notifiers.Delete(ctx, f.tenant, f.owner.ID, n.ID); err != nil {
			t.Fatal(err)
		}
	})
}

func TestExportJobs(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)
		now := time.Now()
		job, _ := transfer.NewJob(f.tenant, transfer.KindExport, now)
		if err := e.r.Exports.Create(ctx, f.tenant, job); err != nil {
			t.Fatal(err)
		}
		_ = job.Start(now)
		_ = job.Report(50, now)
		_ = job.Complete("g/exports/a.zip", 2048, now)
		if err := e.r.Exports.Save(ctx, f.tenant, job); err != nil {
			t.Fatal(err)
		}
		got, err := e.r.Exports.FindByID(ctx, f.tenant, job.ID)
		if err != nil || got.Status != transfer.StatusCompleted || got.Progress != 100 || got.SizeBytes != 2048 || !got.Downloadable() {
			t.Fatalf("%+v %v", got, err)
		}
		list, _ := e.r.Exports.List(ctx, f.tenant)
		purgeNow, _ := e.r.Exports.Purgeable(ctx, now)
		purgeLater, _ := e.r.Exports.Purgeable(ctx, now.Add(8*24*time.Hour))
		if len(list) != 1 || len(purgeNow) != 0 || len(purgeLater) != 1 {
			t.Fatalf("lista=%d purgables ahora=%d tras 8 días=%d", len(list), len(purgeNow), len(purgeLater))
		}
		if err := e.r.Exports.Delete(ctx, f.tenant, job.ID); err != nil {
			t.Fatal(err)
		}
	})
}

func TestLabelTemplates(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f, guest := newFixture(t, e), newFixture(t, e)
		_ = e.r.Groups.AddMember(ctx, membershipOf(guest.owner.ID, f.tenant))
		sheet := &labeling.SheetLayout{PageSize: labeling.PageA4, Columns: 3, Rows: 8, MarginTop: 10, GutterX: 2}
		private, err := e.r.LabelTemplates.Create(ctx, f.tenant, labeling.LabelTemplate{
			GroupID: f.tenant, OwnerID: f.owner.ID, Name: "Privada", Width: 62, Height: 29,
			OutputFormat: labeling.FormatPDF, DPI: 300, CanvasData: []byte(`{"objects":[{"type":"text"}]}`),
			SheetLayout: sheet, OffsetX: 1.5,
		})
		if err != nil {
			t.Fatal(err)
		}
		shared, _ := e.r.LabelTemplates.Create(ctx, f.tenant, labeling.LabelTemplate{
			GroupID: f.tenant, OwnerID: f.owner.ID, Name: "Compartida", Width: 50, Height: 25,
			OutputFormat: labeling.FormatPNG, DPI: 203, IsShared: true,
		})

		mine, _ := e.r.LabelTemplates.ListVisible(ctx, f.tenant, f.owner.ID)
		theirs, _ := e.r.LabelTemplates.ListVisible(ctx, f.tenant, guest.owner.ID)

		if len(mine) != 2 || len(theirs) != 1 || theirs[0].ID != shared.ID {
			t.Fatalf("visibles: propietario=%d invitado=%d", len(mine), len(theirs))
		}
		got, err := e.r.LabelTemplates.FindByID(ctx, f.tenant, private.ID)
		if err != nil || got.SheetLayout == nil || got.SheetLayout.Rows != 8 || got.OffsetX != 1.5 ||
			string(got.CanvasData) == "" || got.DPI != 300 {
			t.Fatalf("ida y vuelta: %+v %v", got, err)
		}
		got.SheetLayout = nil
		got.Name = "Privada v2"
		updated, err := e.r.LabelTemplates.Update(ctx, f.tenant, got)
		if err != nil || updated.SheetLayout != nil || updated.Name != "Privada v2" {
			t.Fatalf("update: %+v %v", updated, err)
		}
		if err := e.r.LabelTemplates.Delete(ctx, f.tenant, private.ID); err != nil {
			t.Fatal(err)
		}
	})
}

func TestEntityTemplatesAndTags(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)
		kitchen := f.location(t, e, "Cocina")
		parent, _ := e.r.Tags.Create(ctx, f.tenant, taxonomy.Tag{GroupID: f.tenant, Name: "Hogar", Color: "#1B365D"})
		child, err := e.r.Tags.Create(ctx, f.tenant, taxonomy.Tag{GroupID: f.tenant, Name: "Cocina", ParentID: ptr(parent.ID)})
		if err != nil {
			t.Fatal(err)
		}
		parents, _ := e.r.Tags.ParentMap(ctx, f.tenant)
		if parents[child.ID] != parent.ID || len(parents) != 1 {
			t.Fatalf("ParentMap = %v", parents)
		}
		child.ParentID = nil
		child.Icon = "mdi:silverware"
		if updated, err := e.r.Tags.Update(ctx, f.tenant, child); err != nil || updated.ParentID != nil {
			t.Fatal(err)
		}
		// Borrar el padre deja a las hijas sin padre.
		child.ParentID = ptr(parent.ID)
		_, _ = e.r.Tags.Update(ctx, f.tenant, child)
		if err := e.r.Tags.Delete(ctx, f.tenant, parent.ID); err != nil {
			t.Fatal(err)
		}
		orphan, _ := e.r.Tags.FindByID(ctx, f.tenant, child.ID)
		if orphan.ParentID != nil {
			t.Fatal("SET NULL en etiquetas")
		}

		tpl, err := e.r.Templates.Create(ctx, f.tenant, taxonomy.EntityTemplate{
			GroupID: f.tenant, Name: "Electrodoméstico", DefaultName: "Lavadora", DefaultQuantity: 1,
			DefaultLocationID: ptr(kitchen.ID), DefaultTagIDs: []vo.ID{child.ID, child.ID},
			IncludeWarrantyFields: true, DefaultLifetimeWarranty: true,
			Fields: []entity.Field{{Name: "Clase", Type: entity.FieldText, TextValue: "A+++"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(tpl.DefaultTagIDs) != 1 || len(tpl.Fields) != 1 || tpl.DefaultLocationID == nil {
			t.Fatalf("plantilla: %+v", tpl)
		}
		instance := tpl.Instantiate(f.itemType.ID, "")
		instance.AssetID, _ = e.r.Entities.NextAssetID(ctx, f.tenant)
		created, err := e.r.Entities.Create(ctx, f.tenant, instance)
		if err != nil || created.Name != "Lavadora" || len(created.Fields) != 1 || *created.ParentID != kitchen.ID {
			t.Fatalf("crear desde plantilla: %+v %v", created, err)
		}
		tpl.Fields = nil
		tpl.DefaultLocationID = nil
		updated, err := e.r.Templates.Update(ctx, f.tenant, tpl)
		if err != nil || len(updated.Fields) != 0 || updated.DefaultLocationID != nil {
			t.Fatalf("update: %+v %v", updated, err)
		}
		list, _ := e.r.Templates.List(ctx, f.tenant)
		if len(list) != 1 {
			t.Fatal("List")
		}
		withDefault, err := e.r.EntityTypes.Create(ctx, f.tenant, entity.EntityType{GroupID: f.tenant, Name: "Línea blanca", DefaultTemplateID: ptr(tpl.ID)})
		if err != nil || withDefault.DefaultTemplateID == nil {
			t.Fatal(err)
		}
		if err := e.r.Templates.Delete(ctx, f.tenant, tpl.ID); err != nil {
			t.Fatal(err)
		}
		reloaded, _ := e.r.EntityTypes.FindByID(ctx, f.tenant, withDefault.ID)
		if reloaded.DefaultTemplateID != nil {
			t.Fatal("borrar la plantilla limpia el tipo (SET NULL)")
		}
	})
}
