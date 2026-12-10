package repo

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/attachment"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/export"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/labeltemplate"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/maintenanceentry"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/notifier"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/predicate"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// --- Adjuntos -------------------------------------------------------------------

type attachmentRepo struct{ *base }

var _ out.AttachmentRepository = (*attachmentRepo)(nil)

func toAttachment(a *gen.Attachment) media.Attachment {
	return media.Attachment{
		ID: fromUUID(a.ID), EntityID: fromUUIDPtr(a.EntityID), ThumbnailID: fromUUIDPtr(a.ThumbnailID),
		Type: media.AttachmentType(a.Type), Primary: a.Primary, Title: a.Title, Path: a.Path, MimeType: a.MimeType,
	}
}

// inEntity limita un adjunto a la entidad indicada de la colección: o bien
// pertenece a ella, o es la miniatura de un adjunto que pertenece a ella.
func inEntity(g, entityID uuid.UUID) predicate.Attachment {
	owned := attachment.And(attachment.EntityID(entityID), attachment.HasEntityWith(entity.GroupID(g)))
	thumb := attachment.HasOriginalWith(attachment.EntityID(entityID), attachment.HasEntityWith(entity.GroupID(g)))
	return attachment.Or(owned, thumb)
}

func (r *attachmentRepo) ListByEntity(ctx context.Context, t vo.TenantID, entityID vo.ID) ([]media.Attachment, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).Attachment.Query().
		Where(attachment.EntityID(toUUID(entityID)), attachment.HasEntityWith(entity.GroupID(g))).
		Order(gen.Asc(attachment.FieldCreatedAt)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]media.Attachment, len(rows))
	for i, a := range rows {
		out[i] = toAttachment(a)
	}
	return out, nil
}

func (r *attachmentRepo) PhotosByEntity(ctx context.Context, t vo.TenantID, ids []vo.ID) (map[vo.ID][]media.Attachment, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	out := map[vo.ID][]media.Attachment{}
	if len(ids) == 0 {
		return out, nil
	}
	uids := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		uids[i] = toUUID(id)
	}
	rows, err := r.c(ctx).Attachment.Query().
		Where(attachment.EntityIDIn(uids...), attachment.TypeEQ(attachment.TypePhoto),
			attachment.HasEntityWith(entity.GroupID(g))).
		Order(gen.Asc(attachment.FieldCreatedAt)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	for _, a := range rows {
		m := toAttachment(a)
		out[*m.EntityID] = append(out[*m.EntityID], m)
	}
	return out, nil
}

func (r *attachmentRepo) FindByID(ctx context.Context, t vo.TenantID, entityID, id vo.ID) (media.Attachment, error) {
	g, err := gid(t)
	if err != nil {
		return media.Attachment{}, err
	}
	a, err := r.c(ctx).Attachment.Query().
		Where(attachment.ID(toUUID(id)), inEntity(g, toUUID(entityID))).Only(ctx)
	if err != nil {
		return media.Attachment{}, mapErr(err)
	}
	return toAttachment(a), nil
}

func (r *attachmentRepo) Create(ctx context.Context, t vo.TenantID, in media.Attachment) (media.Attachment, error) {
	g, err := gid(t)
	if err != nil {
		return media.Attachment{}, err
	}
	if in.EntityID == nil || in.Type == media.TypeThumbnail {
		return media.Attachment{}, domain.NewValidation("entityId", "is required; use LinkThumbnail for thumbnails")
	}
	var created *gen.Attachment
	err = r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := checkEntities(ctx, c, g, "entityId", *in.EntityID); err != nil {
			return err
		}
		a, err := c.Attachment.Create().
			SetID(newID(in.ID)).SetEntityID(toUUID(*in.EntityID)).SetType(attachment.Type(in.Type)).
			SetPrimary(in.Primary).SetTitle(in.Title).SetPath(in.Path).SetMimeType(in.MimeType).Save(ctx)
		created = a
		return mapErr(err)
	})
	if err != nil {
		return media.Attachment{}, err
	}
	return toAttachment(created), nil
}

func (r *attachmentRepo) Update(ctx context.Context, t vo.TenantID, in media.Attachment) (media.Attachment, error) {
	g, err := gid(t)
	if err != nil {
		return media.Attachment{}, err
	}
	if in.EntityID == nil {
		return media.Attachment{}, domain.ErrNotFound
	}
	a, err := r.c(ctx).Attachment.UpdateOneID(toUUID(in.ID)).
		Where(attachment.EntityID(toUUID(*in.EntityID)), attachment.HasEntityWith(entity.GroupID(g))).
		SetTitle(in.Title).SetType(attachment.Type(in.Type)).SetPrimary(in.Primary).Save(ctx)
	if err != nil {
		return media.Attachment{}, mapErr(err)
	}
	return toAttachment(a), nil
}

// Delete borra el adjunto y su miniatura. Los blobs los borra el caso de uso
// cuando ya no los referencia ningún adjunto (CountByPath).
func (r *attachmentRepo) Delete(ctx context.Context, t vo.TenantID, entityID, id vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		a, err := c.Attachment.Query().
			Where(attachment.ID(toUUID(id)), attachment.EntityID(toUUID(entityID)), attachment.HasEntityWith(entity.GroupID(g))).
			Only(ctx)
		if err != nil {
			return mapErr(err)
		}
		if err := c.Attachment.DeleteOneID(a.ID).Exec(ctx); err != nil {
			return mapErr(err)
		}
		if a.ThumbnailID != nil {
			return mapErr(c.Attachment.DeleteOneID(*a.ThumbnailID).Exec(ctx))
		}
		return nil
	})
}

func (r *attachmentRepo) SetPrimary(ctx context.Context, t vo.TenantID, entityID, id vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	e := toUUID(entityID)
	return r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		scope := []predicate.Attachment{attachment.EntityID(e), attachment.HasEntityWith(entity.GroupID(g))}
		n, err := c.Attachment.Update().
			Where(append(scope, attachment.ID(toUUID(id)), attachment.TypeEQ(attachment.TypePhoto))...).
			SetPrimary(true).Save(ctx)
		if err := affected(n, err); err != nil {
			return err
		}
		return mapErr(c.Attachment.Update().
			Where(append(scope, attachment.IDNEQ(toUUID(id)))...).SetPrimary(false).Exec(ctx))
	})
}

func (r *attachmentRepo) LinkThumbnail(ctx context.Context, t vo.TenantID, attachmentID vo.ID, thumb media.Attachment) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		orig, err := c.Attachment.Query().
			Where(attachment.ID(toUUID(attachmentID)), attachment.HasEntityWith(entity.GroupID(g))).Only(ctx)
		if err != nil {
			return mapErr(err)
		}
		th, err := c.Attachment.Create().
			SetID(newID(thumb.ID)).SetType(attachment.TypeThumbnail).SetTitle(thumb.Title).
			SetPath(thumb.Path).SetMimeType(thumb.MimeType).Save(ctx)
		if err != nil {
			return mapErr(err)
		}
		if orig.ThumbnailID != nil {
			if err := c.Attachment.DeleteOneID(*orig.ThumbnailID).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		return mapErr(c.Attachment.UpdateOneID(orig.ID).SetThumbnailID(th.ID).Exec(ctx))
	})
}

func (r *attachmentRepo) MissingThumbnails(ctx context.Context, t vo.TenantID) ([]media.Attachment, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).Attachment.Query().
		Where(attachment.HasEntityWith(entity.GroupID(g)), attachment.ThumbnailIDIsNil(),
			attachment.TypeNEQ(attachment.TypeThumbnail)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	var out []media.Attachment
	for _, a := range rows {
		if m := toAttachment(a); m.NeedsThumbnail() {
			out = append(out, m)
		}
	}
	return out, nil
}

// Paths devuelve las rutas de los adjuntos de la colección y de sus
// miniaturas, sin repetir.
func (r *attachmentRepo) Paths(ctx context.Context, t vo.TenantID) ([]string, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	inGroup := attachment.HasEntityWith(entity.GroupID(g))
	paths, err := r.c(ctx).Attachment.Query().
		Where(attachment.Or(inGroup, attachment.HasOriginalWith(inGroup)), attachment.MimeTypeNEQ(media.ExternalLinkMime)).
		Unique(true).Select(attachment.FieldPath).Strings(ctx)
	return paths, mapErr(err)
}

func (r *attachmentRepo) CountByPath(ctx context.Context, path string) (int, error) {
	n, err := r.c(ctx).Attachment.Query().Where(attachment.Path(path)).Count(ctx)
	return n, mapErr(err)
}

// --- Mantenimiento ----------------------------------------------------------------

type maintenanceRepo struct{ *base }

var _ out.MaintenanceRepository = (*maintenanceRepo)(nil)

func toEntry(m *gen.MaintenanceEntry) maintenance.Entry {
	return maintenance.Entry{
		ID: fromUUID(m.ID), EntityID: fromUUID(m.EntityID), Date: dateFromPtr(m.Date),
		ScheduledDate: dateFromPtr(m.ScheduledDate), Name: m.Name, Description: m.Description, Cost: m.Cost,
	}
}

func statusPredicate(f maintenance.StatusFilter) []predicate.MaintenanceEntry {
	switch f {
	case maintenance.FilterScheduled:
		return []predicate.MaintenanceEntry{maintenanceentry.DateIsNil()}
	case maintenance.FilterCompleted:
		return []predicate.MaintenanceEntry{maintenanceentry.DateNotNil()}
	}
	return nil
}

func (r *maintenanceRepo) list(ctx context.Context, ps ...predicate.MaintenanceEntry) ([]maintenance.Entry, error) {
	rows, err := r.c(ctx).MaintenanceEntry.Query().Where(ps...).
		Order(gen.Asc(maintenanceentry.FieldScheduledDate), gen.Desc(maintenanceentry.FieldDate),
			gen.Asc(maintenanceentry.FieldName)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]maintenance.Entry, len(rows))
	for i, m := range rows {
		out[i] = toEntry(m)
	}
	return out, nil
}

func (r *maintenanceRepo) ListByEntity(ctx context.Context, t vo.TenantID, entityID vo.ID, f maintenance.StatusFilter) ([]maintenance.Entry, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	ps := append(statusPredicate(f),
		maintenanceentry.EntityID(toUUID(entityID)), maintenanceentry.HasEntityWith(entity.GroupID(g)))
	return r.list(ctx, ps...)
}

func (r *maintenanceRepo) List(ctx context.Context, t vo.TenantID, f maintenance.StatusFilter) ([]maintenance.Entry, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	return r.list(ctx, append(statusPredicate(f), maintenanceentry.HasEntityWith(entity.GroupID(g)))...)
}

func (r *maintenanceRepo) FindByID(ctx context.Context, t vo.TenantID, id vo.ID) (maintenance.Entry, error) {
	g, err := gid(t)
	if err != nil {
		return maintenance.Entry{}, err
	}
	m, err := r.c(ctx).MaintenanceEntry.Query().
		Where(maintenanceentry.ID(toUUID(id)), maintenanceentry.HasEntityWith(entity.GroupID(g))).Only(ctx)
	if err != nil {
		return maintenance.Entry{}, mapErr(err)
	}
	return toEntry(m), nil
}

func (r *maintenanceRepo) Create(ctx context.Context, t vo.TenantID, in maintenance.Entry) (maintenance.Entry, error) {
	g, err := gid(t)
	if err != nil {
		return maintenance.Entry{}, err
	}
	var created *gen.MaintenanceEntry
	err = r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := checkEntities(ctx, c, g, "entityId", in.EntityID); err != nil {
			return err
		}
		m, err := c.MaintenanceEntry.Create().
			SetID(newID(in.ID)).SetEntityID(toUUID(in.EntityID)).SetName(in.Name).
			SetDescription(in.Description).SetCost(in.Cost).
			SetNillableDate(dateToPtr(in.Date)).SetNillableScheduledDate(dateToPtr(in.ScheduledDate)).Save(ctx)
		created = m
		return mapErr(err)
	})
	if err != nil {
		return maintenance.Entry{}, err
	}
	return toEntry(created), nil
}

func (r *maintenanceRepo) Update(ctx context.Context, t vo.TenantID, in maintenance.Entry) (maintenance.Entry, error) {
	g, err := gid(t)
	if err != nil {
		return maintenance.Entry{}, err
	}
	upd := r.c(ctx).MaintenanceEntry.UpdateOneID(toUUID(in.ID)).
		Where(maintenanceentry.HasEntityWith(entity.GroupID(g))).
		SetName(in.Name).SetDescription(in.Description).SetCost(in.Cost)
	if d := dateToPtr(in.Date); d != nil {
		upd.SetDate(*d)
	} else {
		upd.ClearDate()
	}
	if d := dateToPtr(in.ScheduledDate); d != nil {
		upd.SetScheduledDate(*d)
	} else {
		upd.ClearScheduledDate()
	}
	m, err := upd.Save(ctx)
	if err != nil {
		return maintenance.Entry{}, mapErr(err)
	}
	return toEntry(m), nil
}

func (r *maintenanceRepo) Delete(ctx context.Context, t vo.TenantID, id vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return affected(r.c(ctx).MaintenanceEntry.Delete().
		Where(maintenanceentry.ID(toUUID(id)), maintenanceentry.HasEntityWith(entity.GroupID(g))).Exec(ctx))
}

// DueOn recorre todas las colecciones (excepción documentada en ADR-010).
func (r *maintenanceRepo) DueOn(ctx context.Context, day vo.DateOnly) ([]out.DueMaintenance, error) {
	start := day.Time()
	rows, err := r.c(ctx).MaintenanceEntry.Query().
		Where(maintenanceentry.DateIsNil(),
			maintenanceentry.ScheduledDateGTE(start),
			maintenanceentry.ScheduledDateLT(start.AddDate(0, 0, 1))).
		WithEntity().All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	result := make([]out.DueMaintenance, 0, len(rows))
	for _, m := range rows {
		if m.Edges.Entity == nil {
			continue
		}
		result = append(result, out.DueMaintenance{
			Tenant: tenantOf(m.Edges.Entity.GroupID), Entry: toEntry(m), EntityName: m.Edges.Entity.Name,
		})
	}
	return result, nil
}

// --- Notifiers ----------------------------------------------------------------------

type notifierRepo struct{ *base }

var _ out.NotifierRepository = (*notifierRepo)(nil)

func toNotifier(n *gen.Notifier) maintenance.Notifier {
	return maintenance.Notifier{
		ID: fromUUID(n.ID), GroupID: tenantOf(n.GroupID), UserID: fromUUID(n.UserID),
		Name: n.Name, URL: n.URL, IsActive: n.IsActive,
	}
}

func (r *notifierRepo) list(ctx context.Context, ps ...predicate.Notifier) ([]maintenance.Notifier, error) {
	rows, err := r.c(ctx).Notifier.Query().Where(ps...).Order(gen.Asc(notifier.FieldName)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]maintenance.Notifier, len(rows))
	for i, n := range rows {
		out[i] = toNotifier(n)
	}
	return out, nil
}

func (r *notifierRepo) ListByUser(ctx context.Context, t vo.TenantID, userID vo.ID) ([]maintenance.Notifier, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	return r.list(ctx, notifier.GroupID(g), notifier.UserID(toUUID(userID)))
}

func (r *notifierRepo) ListActive(ctx context.Context, t vo.TenantID) ([]maintenance.Notifier, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	return r.list(ctx, notifier.GroupID(g), notifier.IsActive(true))
}

func (r *notifierRepo) FindByID(ctx context.Context, t vo.TenantID, userID, id vo.ID) (maintenance.Notifier, error) {
	g, err := gid(t)
	if err != nil {
		return maintenance.Notifier{}, err
	}
	n, err := r.c(ctx).Notifier.Query().
		Where(notifier.ID(toUUID(id)), notifier.GroupID(g), notifier.UserID(toUUID(userID))).Only(ctx)
	if err != nil {
		return maintenance.Notifier{}, mapErr(err)
	}
	return toNotifier(n), nil
}

func (r *notifierRepo) Create(ctx context.Context, t vo.TenantID, in maintenance.Notifier) (maintenance.Notifier, error) {
	g, err := gid(t)
	if err != nil {
		return maintenance.Notifier{}, err
	}
	n, err := r.c(ctx).Notifier.Create().
		SetID(newID(in.ID)).SetGroupID(g).SetUserID(toUUID(in.UserID)).
		SetName(in.Name).SetURL(in.URL).SetIsActive(in.IsActive).Save(ctx)
	if err != nil {
		return maintenance.Notifier{}, mapErr(err)
	}
	return toNotifier(n), nil
}

func (r *notifierRepo) Update(ctx context.Context, t vo.TenantID, in maintenance.Notifier) (maintenance.Notifier, error) {
	g, err := gid(t)
	if err != nil {
		return maintenance.Notifier{}, err
	}
	n, err := r.c(ctx).Notifier.UpdateOneID(toUUID(in.ID)).
		Where(notifier.GroupID(g), notifier.UserID(toUUID(in.UserID))).
		SetName(in.Name).SetURL(in.URL).SetIsActive(in.IsActive).Save(ctx)
	if err != nil {
		return maintenance.Notifier{}, mapErr(err)
	}
	return toNotifier(n), nil
}

func (r *notifierRepo) Delete(ctx context.Context, t vo.TenantID, userID, id vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return affected(r.c(ctx).Notifier.Delete().
		Where(notifier.ID(toUUID(id)), notifier.GroupID(g), notifier.UserID(toUUID(userID))).Exec(ctx))
}

// --- Exportaciones e importaciones --------------------------------------------------

type exportRepo struct{ *base }

var _ out.ExportRepository = (*exportRepo)(nil)

func toJob(e *gen.Export) transfer.Job {
	return transfer.Job{
		ID: fromUUID(e.ID), GroupID: tenantOf(e.GroupID), Kind: transfer.Kind(e.Kind),
		Status: transfer.Status(e.Status), Progress: e.Progress, ArtifactPath: e.ArtifactPath,
		SizeBytes: e.SizeBytes, Error: e.Error, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
}

func (r *exportRepo) Create(ctx context.Context, t vo.TenantID, j transfer.Job) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return mapErr(r.c(ctx).Export.Create().
		SetID(newID(j.ID)).SetGroupID(g).SetKind(export.Kind(j.Kind)).SetStatus(export.Status(j.Status)).
		SetProgress(j.Progress).SetArtifactPath(j.ArtifactPath).SetSizeBytes(j.SizeBytes).SetError(j.Error).
		Exec(ctx))
}

func (r *exportRepo) FindByID(ctx context.Context, t vo.TenantID, id vo.ID) (transfer.Job, error) {
	g, err := gid(t)
	if err != nil {
		return transfer.Job{}, err
	}
	e, err := r.c(ctx).Export.Query().Where(export.ID(toUUID(id)), export.GroupID(g)).Only(ctx)
	if err != nil {
		return transfer.Job{}, mapErr(err)
	}
	return toJob(e), nil
}

func (r *exportRepo) List(ctx context.Context, t vo.TenantID) ([]transfer.Job, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).Export.Query().Where(export.GroupID(g)).
		Order(gen.Desc(export.FieldCreatedAt)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]transfer.Job, len(rows))
	for i, e := range rows {
		out[i] = toJob(e)
	}
	return out, nil
}

func (r *exportRepo) Save(ctx context.Context, t vo.TenantID, j transfer.Job) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return mapErr(r.c(ctx).Export.UpdateOneID(toUUID(j.ID)).Where(export.GroupID(g)).
		SetStatus(export.Status(j.Status)).SetProgress(j.Progress).SetArtifactPath(j.ArtifactPath).
		SetSizeBytes(j.SizeBytes).SetError(j.Error).Exec(ctx))
}

func (r *exportRepo) Delete(ctx context.Context, t vo.TenantID, id vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return affected(r.c(ctx).Export.Delete().Where(export.ID(toUUID(id)), export.GroupID(g)).Exec(ctx))
}

// Purgeable recorre todas las colecciones (excepción documentada en ADR-010).
func (r *exportRepo) Purgeable(ctx context.Context, now time.Time) ([]transfer.Job, error) {
	rows, err := r.c(ctx).Export.Query().
		Where(export.StatusIn(export.StatusCompleted, export.StatusFailed),
			export.UpdatedAtLT(now.UTC().Add(-transfer.Retention))).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]transfer.Job, len(rows))
	for i, e := range rows {
		out[i] = toJob(e)
	}
	return out, nil
}

// --- Plantillas de etiquetas ---------------------------------------------------------

type labelTemplateRepo struct{ *base }

var _ out.LabelTemplateRepository = (*labelTemplateRepo)(nil)

func toLabelTemplate(l *gen.LabelTemplate) (labeling.LabelTemplate, error) {
	out := labeling.LabelTemplate{
		ID: fromUUID(l.ID), GroupID: tenantOf(l.GroupID), OwnerID: fromUUID(l.OwnerID), Name: l.Name,
		Description: l.Description, Width: l.Width, Height: l.Height, Preset: l.Preset, IsShared: l.IsShared,
		CanvasData: []byte(l.CanvasData), OutputFormat: labeling.OutputFormat(l.OutputFormat), DPI: l.Dpi,
		OffsetX: l.OffsetX, OffsetY: l.OffsetY,
	}
	if len(l.SheetLayout) > 0 && string(l.SheetLayout) != "null" {
		var s labeling.SheetLayout
		if err := json.Unmarshal(l.SheetLayout, &s); err != nil {
			return labeling.LabelTemplate{}, err
		}
		out.SheetLayout = &s
	}
	return out, nil
}

func sheetJSON(s *labeling.SheetLayout) ([]byte, error) {
	if s == nil {
		return nil, nil
	}
	return json.Marshal(s)
}

func canvasJSON(b []byte) []byte {
	if len(b) == 0 {
		return nil
	}
	return b
}

func (r *labelTemplateRepo) ListVisible(ctx context.Context, t vo.TenantID, userID vo.ID) ([]labeling.LabelTemplate, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).LabelTemplate.Query().
		Where(labeltemplate.GroupID(g),
			labeltemplate.Or(labeltemplate.OwnerID(toUUID(userID)), labeltemplate.IsShared(true))).
		Order(gen.Asc(labeltemplate.FieldName)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]labeling.LabelTemplate, 0, len(rows))
	for _, l := range rows {
		lt, err := toLabelTemplate(l)
		if err != nil {
			return nil, err
		}
		out = append(out, lt)
	}
	return out, nil
}

func (r *labelTemplateRepo) FindByID(ctx context.Context, t vo.TenantID, id vo.ID) (labeling.LabelTemplate, error) {
	g, err := gid(t)
	if err != nil {
		return labeling.LabelTemplate{}, err
	}
	l, err := r.c(ctx).LabelTemplate.Query().Where(labeltemplate.ID(toUUID(id)), labeltemplate.GroupID(g)).Only(ctx)
	if err != nil {
		return labeling.LabelTemplate{}, mapErr(err)
	}
	return toLabelTemplate(l)
}

func (r *labelTemplateRepo) Create(ctx context.Context, t vo.TenantID, in labeling.LabelTemplate) (labeling.LabelTemplate, error) {
	g, err := gid(t)
	if err != nil {
		return labeling.LabelTemplate{}, err
	}
	sheet, err := sheetJSON(in.SheetLayout)
	if err != nil {
		return labeling.LabelTemplate{}, err
	}
	l, err := r.c(ctx).LabelTemplate.Create().
		SetID(newID(in.ID)).SetGroupID(g).SetOwnerID(toUUID(in.OwnerID)).SetName(in.Name).
		SetDescription(in.Description).SetWidth(in.Width).SetHeight(in.Height).SetPreset(in.Preset).
		SetIsShared(in.IsShared).SetCanvasData(canvasJSON(in.CanvasData)).SetOutputFormat(string(in.OutputFormat)).
		SetDpi(in.DPI).SetSheetLayout(sheet).SetOffsetX(in.OffsetX).SetOffsetY(in.OffsetY).Save(ctx)
	if err != nil {
		return labeling.LabelTemplate{}, mapErr(err)
	}
	return toLabelTemplate(l)
}

func (r *labelTemplateRepo) Update(ctx context.Context, t vo.TenantID, in labeling.LabelTemplate) (labeling.LabelTemplate, error) {
	g, err := gid(t)
	if err != nil {
		return labeling.LabelTemplate{}, err
	}
	sheet, err := sheetJSON(in.SheetLayout)
	if err != nil {
		return labeling.LabelTemplate{}, err
	}
	l, err := r.c(ctx).LabelTemplate.UpdateOneID(toUUID(in.ID)).Where(labeltemplate.GroupID(g)).
		SetName(in.Name).SetDescription(in.Description).SetWidth(in.Width).SetHeight(in.Height).
		SetPreset(in.Preset).SetIsShared(in.IsShared).SetCanvasData(canvasJSON(in.CanvasData)).
		SetOutputFormat(string(in.OutputFormat)).SetDpi(in.DPI).SetSheetLayout(sheet).
		SetOffsetX(in.OffsetX).SetOffsetY(in.OffsetY).Save(ctx)
	if err != nil {
		return labeling.LabelTemplate{}, mapErr(err)
	}
	return toLabelTemplate(l)
}

func (r *labelTemplateRepo) Delete(ctx context.Context, t vo.TenantID, id vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return affected(r.c(ctx).LabelTemplate.Delete().
		Where(labeltemplate.ID(toUUID(id)), labeltemplate.GroupID(g)).Exec(ctx))
}
