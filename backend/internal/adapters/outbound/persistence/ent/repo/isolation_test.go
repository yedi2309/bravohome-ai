package repo_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// victimData son registros de la colección A que la colección B intenta
// alcanzar.
type victimData struct {
	item       entity.Entity
	tag        taxonomy.Tag
	tmpl       taxonomy.EntityTemplate
	attachment media.Attachment
	entry      maintenance.Entry
	notifier   maintenance.Notifier
	job        transfer.Job
	label      labeling.LabelTemplate
	invitation identity.Invitation
}

func seedVictim(t *testing.T, e *env, a fixture) victimData {
	t.Helper()
	ctx := context.Background()
	var v victimData
	var err error
	v.item = a.newEntity(t, e, "Cámara de fotos", false, nil, nil)
	if v.tag, err = e.r.Tags.Create(ctx, a.tenant, taxonomy.Tag{GroupID: a.tenant, Name: "Privado"}); err != nil {
		t.Fatal(err)
	}
	if v.tmpl, err = e.r.Templates.Create(ctx, a.tenant, taxonomy.EntityTemplate{GroupID: a.tenant, Name: "Plantilla A"}); err != nil {
		t.Fatal(err)
	}
	if v.attachment, err = e.r.Attachments.Create(ctx, a.tenant, media.Attachment{
		EntityID: ptr(v.item.ID), Type: media.TypePhoto, Path: "a/documents/hash", MimeType: "image/jpeg",
	}); err != nil {
		t.Fatal(err)
	}
	if v.entry, err = e.r.Maintenance.Create(ctx, a.tenant, maintenance.Entry{
		EntityID: v.item.ID, Name: "Limpiar sensor", ScheduledDate: vo.NewDateOnly(2026, 12, 24),
	}); err != nil {
		t.Fatal(err)
	}
	if v.notifier, err = e.r.Notifiers.Create(ctx, a.tenant, maintenance.Notifier{
		GroupID: a.tenant, UserID: a.owner.ID, Name: "ntfy", URL: "ntfy://secret@host/topic", IsActive: true,
	}); err != nil {
		t.Fatal(err)
	}
	job, _ := transfer.NewJob(a.tenant, transfer.KindExport, time.Now())
	if err = e.r.Exports.Create(ctx, a.tenant, job); err != nil {
		t.Fatal(err)
	}
	v.job = job
	if v.label, err = e.r.LabelTemplates.Create(ctx, a.tenant, labeling.LabelTemplate{
		GroupID: a.tenant, OwnerID: a.owner.ID, Name: "Etiqueta A", Width: 50, Height: 25,
		OutputFormat: labeling.FormatPNG, DPI: 300, IsShared: true,
	}); err != nil {
		t.Fatal(err)
	}
	v.invitation = identity.Invitation{
		ID: vo.NewID(), GroupID: a.tenant, TokenHash: []byte("hash-" + vo.NewID().String()),
		ExpiresAt: time.Now().Add(time.Hour), Uses: 1,
	}
	if err = e.r.Invitations.Create(ctx, v.invitation); err != nil {
		t.Fatal(err)
	}
	return v
}

// TestCrossTenantReadsAndWritesAreBlocked: la colección B no puede leer,
// modificar ni borrar nada de la colección A, aunque conozca los UUID.
func TestCrossTenantReadsAndWritesAreBlocked(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		a, b := newFixture(t, e), newFixture(t, e)
		v := seedVictim(t, e, a)
		B := b.tenant

		checks := map[string]error{}
		_, checks["entity.find"] = e.r.Entities.FindByID(ctx, B, v.item.ID)
		upd := v.item
		upd.Name = "pwned"
		_, checks["entity.update"] = e.r.Entities.Update(ctx, B, upd)
		checks["entity.delete"] = e.r.Entities.Delete(ctx, B, v.item.ID)
		checks["entity.setAsset"] = e.r.Entities.SetAssetID(ctx, B, v.item.ID, 999)
		checks["entity.setTags"] = e.r.Entities.SetTags(ctx, B, v.item.ID, nil)
		_, checks["tag.find"] = e.r.Tags.FindByID(ctx, B, v.tag.ID)
		tg := v.tag
		tg.Name = "pwned"
		_, checks["tag.update"] = e.r.Tags.Update(ctx, B, tg)
		checks["tag.delete"] = e.r.Tags.Delete(ctx, B, v.tag.ID)
		_, checks["template.find"] = e.r.Templates.FindByID(ctx, B, v.tmpl.ID)
		tp := v.tmpl
		tp.Name = "pwned"
		_, checks["template.update"] = e.r.Templates.Update(ctx, B, tp)
		checks["template.delete"] = e.r.Templates.Delete(ctx, B, v.tmpl.ID)
		_, checks["type.find"] = e.r.EntityTypes.FindByID(ctx, B, a.itemType.ID)
		checks["type.delete"] = e.r.EntityTypes.Delete(ctx, B, a.locType.ID)
		_, checks["attachment.find"] = e.r.Attachments.FindByID(ctx, B, v.item.ID, v.attachment.ID)
		att := v.attachment
		att.Title = "pwned"
		_, checks["attachment.update"] = e.r.Attachments.Update(ctx, B, att)
		checks["attachment.delete"] = e.r.Attachments.Delete(ctx, B, v.item.ID, v.attachment.ID)
		checks["attachment.primary"] = e.r.Attachments.SetPrimary(ctx, B, v.item.ID, v.attachment.ID)
		checks["attachment.thumb"] = e.r.Attachments.LinkThumbnail(ctx, B, v.attachment.ID, media.Attachment{Path: "x", MimeType: "image/webp"})
		_, checks["maintenance.find"] = e.r.Maintenance.FindByID(ctx, B, v.entry.ID)
		en := v.entry
		en.Name = "pwned"
		_, checks["maintenance.update"] = e.r.Maintenance.Update(ctx, B, en)
		checks["maintenance.delete"] = e.r.Maintenance.Delete(ctx, B, v.entry.ID)
		_, checks["notifier.find"] = e.r.Notifiers.FindByID(ctx, B, a.owner.ID, v.notifier.ID)
		nf := v.notifier
		nf.URL = "ntfy://attacker"
		_, checks["notifier.update"] = e.r.Notifiers.Update(ctx, B, nf)
		checks["notifier.delete"] = e.r.Notifiers.Delete(ctx, B, a.owner.ID, v.notifier.ID)
		_, checks["export.find"] = e.r.Exports.FindByID(ctx, B, v.job.ID)
		checks["export.save"] = e.r.Exports.Save(ctx, B, v.job)
		checks["export.delete"] = e.r.Exports.Delete(ctx, B, v.job.ID)
		_, checks["label.find"] = e.r.LabelTemplates.FindByID(ctx, B, v.label.ID)
		lb := v.label
		lb.Name = "pwned"
		_, checks["label.update"] = e.r.LabelTemplates.Update(ctx, B, lb)
		checks["label.delete"] = e.r.LabelTemplates.Delete(ctx, B, v.label.ID)
		checks["invitation.delete"] = e.r.Invitations.Delete(ctx, B, v.invitation.ID)
		inv := v.invitation
		inv.GroupID = B
		checks["invitation.save"] = e.r.Invitations.Save(ctx, inv)
		_, checks["membership"] = e.r.Groups.Membership(ctx, B, a.owner.ID)
		checks["member.remove"] = e.r.Groups.RemoveMember(ctx, B, a.owner.ID)

		for name, err := range checks {
			if !isNotFoundOrValidation(err) {
				t.Errorf("%s: se esperaba ErrNotFound, se obtuvo %v", name, err)
			}
		}

		// Los datos de A siguen intactos.
		got, err := e.r.Entities.FindByID(ctx, a.tenant, v.item.ID)
		if err != nil || got.Name != v.item.Name {
			t.Fatalf("A fue modificada: %+v %v", got, err)
		}
		if _, err := e.r.Attachments.FindByID(ctx, a.tenant, v.item.ID, v.attachment.ID); err != nil {
			t.Fatal("el adjunto de A desapareció")
		}
		n, err := e.r.Notifiers.FindByID(ctx, a.tenant, a.owner.ID, v.notifier.ID)
		if err != nil || n.URL != v.notifier.URL {
			t.Fatal("el notifier de A fue modificado")
		}
	})
}

// isNotFoundOrValidation acepta los dos modos en que un repositorio niega
// el acceso sin revelar la existencia del recurso.
func isNotFoundOrValidation(err error) bool {
	return err != nil && (errorsIs(err, domain.ErrNotFound) || isValidation(err))
}

// TestCrossTenantListsAreFiltered: los listados de B no incluyen nada de A.
func TestCrossTenantListsAreFiltered(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		a, b := newFixture(t, e), newFixture(t, e)
		v := seedVictim(t, e, a)
		B := b.tenant

		q, _ := dto.NewEntityQuery(dto.RawEntityQuery{PageSize: 1000, IncludeArchived: true})
		page, _, err := e.r.Entities.List(ctx, B, q, nil)
		if err != nil || slices.ContainsFunc(page.Items, func(x entity.Entity) bool { return x.ID == v.item.ID }) {
			t.Fatal("List filtra mal")
		}
		restricted, _, err := e.r.Entities.List(ctx, B, q, []vo.ID{v.item.ID})
		if err != nil || restricted.Total != 0 {
			t.Fatal("restrictTo con IDs ajenos debe devolver vacío")
		}
		if got, _ := e.r.Entities.FindByAssetID(ctx, B, v.item.AssetID); slices.ContainsFunc(got, func(x entity.Entity) bool { return x.ID == v.item.ID }) {
			t.Fatal("FindByAssetID filtra mal")
		}
		nodes, _ := e.r.Entities.Nodes(ctx, B, []vo.ID{v.item.ID})
		anc, _ := e.r.Entities.Ancestors(ctx, B, v.item.ID)
		tags, _ := e.r.Entities.TagIDs(ctx, B, v.item.ID)
		if len(nodes) != 0 || len(anc) != 0 || len(tags) != 0 {
			t.Fatal("jerarquía o etiquetas ajenas visibles")
		}
		tree, _ := e.r.Entities.Tree(ctx, B, true)
		for _, n := range flatten(tree) {
			if n == v.item.ID {
				t.Fatal("Tree incluye entidades ajenas")
			}
		}
		allTags, _ := e.r.Tags.List(ctx, B)
		templates, _ := e.r.Templates.List(ctx, B)
		atts, _ := e.r.Attachments.ListByEntity(ctx, B, v.item.ID)
		photos, _ := e.r.Attachments.PhotosByEntity(ctx, B, []vo.ID{v.item.ID})
		entries, _ := e.r.Maintenance.List(ctx, B, maintenance.FilterBoth)
		byEntity, _ := e.r.Maintenance.ListByEntity(ctx, B, v.item.ID, maintenance.FilterBoth)
		notifiers, _ := e.r.Notifiers.ListActive(ctx, B)
		jobs, _ := e.r.Exports.List(ctx, B)
		labels, _ := e.r.LabelTemplates.ListVisible(ctx, B, b.owner.ID)
		invs, _ := e.r.Invitations.List(ctx, B)
		members, _ := e.r.Groups.Members(ctx, B)
		missing, _ := e.r.Attachments.MissingThumbnails(ctx, B)
		paths, _ := e.r.Attachments.Paths(ctx, B)
		dump, err := e.r.Snapshots.Dump(ctx, B)
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) != 0 || len(dump.Attachments) != 0 || len(dump.Maintenance) != 0 || len(dump.LabelTemplates) != 0 ||
			len(dump.Templates) != 0 || slices.ContainsFunc(dump.Entities, func(x entity.Entity) bool { return x.ID == v.item.ID }) ||
			slices.ContainsFunc(dump.Tags, func(x taxonomy.Tag) bool { return x.ID == v.tag.ID }) {
			t.Fatal("el volcado o las rutas de B incluyen datos de A")
		}
		fieldNames, _ := e.r.Entities.FieldNames(ctx, B)
		if slices.ContainsFunc(allTags, func(x taxonomy.Tag) bool { return x.ID == v.tag.ID }) ||
			len(templates) != 0 || len(atts) != 0 || len(entries) != 0 || len(byEntity) != 0 ||
			len(notifiers) != 0 || len(jobs) != 0 || len(labels) != 0 || len(invs) != 0 ||
			len(missing) != 0 || len(fieldNames) != 0 || len(photos) != 0 {
			t.Fatal("algún listado de B incluye datos de A")
		}
		if len(members) != 1 || members[0].UserID != b.owner.ID {
			t.Fatal("Members de B incluye usuarios de A")
		}
		counts, _ := e.r.Tags.CountEntities(ctx, B)
		parents, _ := e.r.Tags.ParentMap(ctx, B)
		if _, ok := counts[v.tag.ID]; ok || len(parents) != 0 {
			t.Fatal("agregados de etiquetas incluyen datos de A")
		}
	})
}

// TestCrossTenantReferencesAreRejected: B no puede enlazar sus filas con
// filas de A (padre, ubicación, tipo, etiquetas, plantilla, entidad).
func TestCrossTenantReferencesAreRejected(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		a, b := newFixture(t, e), newFixture(t, e)
		v := seedVictim(t, e, a)
		B := b.tenant
		parentB := b.newEntity(t, e, "Caja B", false, nil, nil)
		locB := b.location(t, e, "Trastero B")

		cases := map[string]entity.Entity{
			"parent ajeno":    {GroupID: B, TypeID: b.itemType.ID, Name: "x", ParentID: ptr(v.item.ID)},
			"ubicación ajena": {GroupID: B, TypeID: b.itemType.ID, Name: "x", ParentID: ptr(parentB.ID), LocationID: ptr(v.item.ID)},
			"tipo ajeno":      {GroupID: B, TypeID: a.itemType.ID, Name: "x", ParentID: ptr(locB.ID)},
		}
		for name, ent := range cases {
			if _, err := e.r.Entities.Create(ctx, B, ent); !isValidation(err) {
				t.Errorf("create con %s: se esperaba error de validación, se obtuvo %v", name, err)
			}
		}
		moved := parentB
		moved.ParentID = ptr(v.item.ID)
		if _, err := e.r.Entities.Update(ctx, B, moved); !isValidation(err) {
			t.Errorf("update con padre ajeno: %v", err)
		}
		if err := e.r.Entities.SetTags(ctx, B, parentB.ID, []vo.ID{v.tag.ID}); !isValidation(err) {
			t.Errorf("etiqueta ajena: %v", err)
		}
		if _, err := e.r.Tags.Create(ctx, B, taxonomy.Tag{GroupID: B, Name: "hija", ParentID: ptr(v.tag.ID)}); !isValidation(err) {
			t.Errorf("etiqueta padre ajena: %v", err)
		}
		if _, err := e.r.Templates.Create(ctx, B, taxonomy.EntityTemplate{GroupID: B, Name: "t", DefaultLocationID: ptr(v.item.ID)}); !isValidation(err) {
			t.Errorf("ubicación de plantilla ajena: %v", err)
		}
		if _, err := e.r.Templates.Create(ctx, B, taxonomy.EntityTemplate{GroupID: B, Name: "t", DefaultTagIDs: []vo.ID{v.tag.ID}}); !isValidation(err) {
			t.Errorf("etiquetas de plantilla ajenas: %v", err)
		}
		if _, err := e.r.EntityTypes.Create(ctx, B, entity.EntityType{GroupID: B, Name: "T", DefaultTemplateID: ptr(v.tmpl.ID)}); !isValidation(err) {
			t.Errorf("plantilla por defecto ajena: %v", err)
		}
		if _, err := e.r.Attachments.Create(ctx, B, media.Attachment{EntityID: ptr(v.item.ID), Type: media.TypeReceipt, Path: "p"}); !isValidation(err) {
			t.Errorf("adjunto a entidad ajena: %v", err)
		}
		if _, err := e.r.Maintenance.Create(ctx, B, maintenance.Entry{EntityID: v.item.ID, Name: "x", Date: vo.NewDateOnly(2026, 1, 1)}); !isValidation(err) {
			t.Errorf("mantenimiento de entidad ajena: %v", err)
		}
	})
}

// TestZeroTenantIsForbidden: ningún repositorio acepta un tenant vacío.
func TestZeroTenantIsForbidden(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		var zero vo.TenantID
		q, _ := dto.NewEntityQuery(dto.RawEntityQuery{})
		_, err1 := e.r.Entities.FindByID(ctx, zero, vo.NewID())
		_, _, err2 := e.r.Entities.List(ctx, zero, q, nil)
		_, err3 := e.r.Tags.List(ctx, zero)
		_, err4 := e.r.Groups.Get(ctx, zero)
		_, err5 := e.r.Maintenance.List(ctx, zero, maintenance.FilterBoth)
		_, err6 := e.r.LabelTemplates.ListVisible(ctx, zero, vo.NewID())
		err7 := e.r.Exports.Create(ctx, zero, transfer.Job{})
		_, err8 := e.r.Entities.WipeInventory(ctx, zero, dto.WipeOptions{WipeLocations: true})
		_, err9 := e.r.Statistics.Totals(ctx, zero, vo.DateOnly{})
		_, err10 := e.r.Statistics.ValueByTag(ctx, zero)
		_, err11 := e.r.Entities.TagIDsByEntity(ctx, zero, []vo.ID{vo.NewID()})
		_, err12 := e.r.Snapshots.Dump(ctx, zero)
		err13 := e.r.Snapshots.Restore(ctx, zero, transfer.Snapshot{})
		_, err14 := e.r.Attachments.Paths(ctx, zero)
		_, err15 := e.r.Entities.NormalizeDates(ctx, zero)
		for i, err := range []error{err1, err2, err3, err4, err5, err6, err7, err8, err9, err10, err11, err12, err13, err14, err15} {
			if !errorsIs(err, domain.ErrForbidden) {
				t.Errorf("caso %d: se esperaba ErrForbidden, se obtuvo %v", i+1, err)
			}
		}
	})
}

func flatten(nodes []dto.TreeNode) []vo.ID {
	var out []vo.ID
	for _, n := range nodes {
		out = append(out, n.ID)
		out = append(out, flatten(n.Children)...)
	}
	return out
}

// TestStatisticsAndBatchReadsAreIsolated: los agregados y las lecturas por
// lotes solo ven datos de la colección pedida.
func TestStatisticsAndBatchReadsAreIsolated(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		a, b := newFixture(t, e), newFixture(t, e)
		v := seedVictim(t, e, a)
		if err := e.r.Entities.SetTags(ctx, a.tenant, v.item.ID, []vo.ID{v.tag.ID}); err != nil {
			t.Fatal(err)
		}

		tags, err := e.r.Entities.TagIDsByEntity(ctx, b.tenant, []vo.ID{v.item.ID})
		if err != nil || len(tags) != 0 {
			t.Fatalf("TagIDsByEntity filtró datos de otra colección: %v %v", tags, err)
		}
		own, err := e.r.Entities.TagIDsByEntity(ctx, a.tenant, []vo.ID{v.item.ID})
		if err != nil || len(own[v.item.ID]) != 1 {
			t.Fatalf("TagIDsByEntity propio: %v %v", own, err)
		}

		sa, err := e.r.Statistics.Totals(ctx, a.tenant, vo.NewDateOnly(2026, 1, 1))
		if err != nil {
			t.Fatal(err)
		}
		sb, err := e.r.Statistics.Totals(ctx, b.tenant, vo.NewDateOnly(2026, 1, 1))
		if err != nil {
			t.Fatal(err)
		}
		if sa.TotalItems != 1 || sb.TotalItems != 0 || sb.TotalTags != 6 || sa.TotalTags != 7 || sb.TotalUsers != 1 {
			t.Fatalf("Totals mezcla colecciones: A=%+v B=%+v", sa, sb)
		}
		byTag, err := e.r.Statistics.ValueByTag(ctx, b.tenant)
		if err != nil {
			t.Fatal(err)
		}
		for _, tt := range byTag {
			if tt.ID == v.tag.ID {
				t.Fatal("ValueByTag devolvió una etiqueta de otra colección")
			}
		}
		byLoc, err := e.r.Statistics.ValueByLocation(ctx, b.tenant)
		if err != nil {
			t.Fatal(err)
		}
		if len(byLoc) != 8 {
			t.Fatalf("ValueByLocation de B debe tener sus 8 ubicaciones, tiene %d", len(byLoc))
		}
		pts, err := e.r.Statistics.Purchases(ctx, b.tenant, vo.NewDateOnly(2100, 1, 1))
		if err != nil || len(pts) != 0 {
			t.Fatalf("Purchases de B: %v %v", pts, err)
		}
	})
}
