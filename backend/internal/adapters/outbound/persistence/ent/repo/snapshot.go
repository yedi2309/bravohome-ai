package repo

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/attachment"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entitytemplate"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entitytype"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/labeltemplate"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/maintenanceentry"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/tag"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/templatefield"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	dent "github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// bulkChunk acota las filas por INSERT múltiple (límite de variables SQL).
const bulkChunk = 200

type snapshotRepo struct{ *base }

var _ out.SnapshotRepository = (*snapshotRepo)(nil)

// Dump lee las 10 tablas de la colección.
func (r *snapshotRepo) Dump(ctx context.Context, t vo.TenantID) (transfer.Snapshot, error) {
	g, err := gid(t)
	if err != nil {
		return transfer.Snapshot{}, err
	}
	var s transfer.Snapshot
	c := r.c(ctx)

	types, err := c.EntityType.Query().Where(entitytype.GroupID(g)).Order(gen.Asc(entitytype.FieldName)).All(ctx)
	if err != nil {
		return s, mapErr(err)
	}
	for _, et := range types {
		s.EntityTypes = append(s.EntityTypes, toEntityType(et))
	}

	tags, err := c.Tag.Query().Where(tag.GroupID(g)).Order(gen.Asc(tag.FieldName)).All(ctx)
	if err != nil {
		return s, mapErr(err)
	}
	for _, tg := range tags {
		s.Tags = append(s.Tags, toTag(tg))
	}

	ents, err := c.Entity.Query().Where(entity.GroupID(g)).WithFields().
		WithTags(func(q *gen.TagQuery) { q.Select(tag.FieldID) }).
		Order(gen.Asc(entity.FieldCreatedAt), gen.Asc(entity.FieldID)).All(ctx)
	if err != nil {
		return s, mapErr(err)
	}
	for _, e := range ents {
		s.Entities = append(s.Entities, toEntity(e))
		for _, tg := range e.Edges.Tags {
			s.TagLinks = append(s.TagLinks, transfer.TagLink{EntityID: fromUUID(e.ID), TagID: fromUUID(tg.ID)})
		}
	}

	tpls, err := c.EntityTemplate.Query().Where(entitytemplate.GroupID(g)).WithFields().
		Order(gen.Asc(entitytemplate.FieldName)).All(ctx)
	if err != nil {
		return s, mapErr(err)
	}
	for _, tp := range tpls {
		s.Templates = append(s.Templates, toTemplate(tp))
	}

	inGroup := attachment.HasEntityWith(entity.GroupID(g))
	atts, err := c.Attachment.Query().Where(attachment.Or(inGroup, attachment.HasOriginalWith(inGroup))).
		Order(gen.Asc(attachment.FieldCreatedAt), gen.Asc(attachment.FieldID)).All(ctx)
	if err != nil {
		return s, mapErr(err)
	}
	for _, a := range atts {
		s.Attachments = append(s.Attachments, toAttachment(a))
	}

	mes, err := c.MaintenanceEntry.Query().Where(maintenanceentry.HasEntityWith(entity.GroupID(g))).
		Order(gen.Asc(maintenanceentry.FieldCreatedAt), gen.Asc(maintenanceentry.FieldID)).All(ctx)
	if err != nil {
		return s, mapErr(err)
	}
	for _, m := range mes {
		s.Maintenance = append(s.Maintenance, toEntry(m))
	}

	lts, err := c.LabelTemplate.Query().Where(labeltemplate.GroupID(g)).Order(gen.Asc(labeltemplate.FieldName)).All(ctx)
	if err != nil {
		return s, mapErr(err)
	}
	for _, l := range lts {
		lt, err := toLabelTemplate(l)
		if err != nil {
			return s, err
		}
		s.LabelTemplates = append(s.LabelTemplates, lt)
	}
	return s, nil
}

// Restore sustituye los datos de la colección por s (ya remapeada). Los
// datos que hubiera (solo los de bootstrap: tipos, ubicaciones y etiquetas
// por defecto) se borran primero. Las FKs circulares (tipo -> plantilla ->
// ubicación -> tipo) y las jerarquías se insertan sin referencias y se
// parchean en una segunda pasada.
func (r *snapshotRepo) Restore(ctx context.Context, t vo.TenantID, s transfer.Snapshot) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		items, err := c.Entity.Query().
			Where(entity.GroupID(g), entity.HasEntityTypeWith(entitytype.IsLocation(false))).Exist(ctx)
		if err != nil {
			return mapErr(err)
		}
		if items {
			return domain.ErrConflict
		}
		if err := clearCollection(ctx, c, g); err != nil {
			return err
		}
		if err := restoreTaxonomy(ctx, c, g, s); err != nil {
			return err
		}
		if err := restoreEntities(ctx, c, g, s); err != nil {
			return err
		}
		if err := restoreTemplates(ctx, c, g, s); err != nil {
			return err
		}
		if err := restoreAttachments(ctx, c, s.Attachments); err != nil {
			return err
		}
		return restoreRest(ctx, c, g, s)
	})
}

// clearCollection borra los datos de colección en orden de dependencias.
func clearCollection(ctx context.Context, c *gen.Client, g uuid.UUID) error {
	inGroup := attachment.HasEntityWith(entity.GroupID(g))
	thumbs, err := c.Attachment.Query().Where(inGroup, attachment.ThumbnailIDNotNil()).
		Select(attachment.FieldThumbnailID).All(ctx)
	if err != nil {
		return mapErr(err)
	}
	var thumbIDs []uuid.UUID
	for _, a := range thumbs {
		thumbIDs = append(thumbIDs, *a.ThumbnailID)
	}
	steps := []func() (int, error){
		func() (int, error) { return c.Attachment.Delete().Where(inGroup).Exec(ctx) },
		func() (int, error) { return c.Attachment.Delete().Where(attachment.IDIn(thumbIDs...)).Exec(ctx) },
		func() (int, error) {
			return c.EntityType.Update().Where(entitytype.GroupID(g)).ClearDefaultTemplateID().Save(ctx)
		},
		func() (int, error) { return c.EntityTemplate.Delete().Where(entitytemplate.GroupID(g)).Exec(ctx) },
		func() (int, error) { return c.Entity.Delete().Where(entity.GroupID(g)).Exec(ctx) },
		func() (int, error) { return c.Tag.Delete().Where(tag.GroupID(g)).Exec(ctx) },
		func() (int, error) { return c.EntityType.Delete().Where(entitytype.GroupID(g)).Exec(ctx) },
		func() (int, error) { return c.LabelTemplate.Delete().Where(labeltemplate.GroupID(g)).Exec(ctx) },
	}
	for _, step := range steps {
		if _, err := step(); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

func inChunks[T any](items []T, fn func([]T) error) error {
	for chunk := range slices.Chunk(items, bulkChunk) {
		if err := fn(chunk); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// restoreTaxonomy inserta tipos (sin plantilla por defecto) y etiquetas
// (sin padre), y después enlaza los padres de las etiquetas.
func restoreTaxonomy(ctx context.Context, c *gen.Client, g uuid.UUID, s transfer.Snapshot) error {
	err := inChunks(s.EntityTypes, func(chunk []dent.EntityType) error {
		b := make([]*gen.EntityTypeCreate, len(chunk))
		for i, et := range chunk {
			b[i] = c.EntityType.Create().SetID(toUUID(et.ID)).SetGroupID(g).SetName(et.Name).
				SetDescription(et.Description).SetIsLocation(et.IsLocation).SetIcon(et.Icon.String())
		}
		return c.EntityType.CreateBulk(b...).Exec(ctx)
	})
	if err != nil {
		return err
	}
	err = inChunks(s.Tags, func(chunk []taxonomy.Tag) error {
		b := make([]*gen.TagCreate, len(chunk))
		for i, tg := range chunk {
			b[i] = c.Tag.Create().SetID(toUUID(tg.ID)).SetGroupID(g).SetName(tg.Name).
				SetDescription(tg.Description).SetColor(tg.Color).SetIcon(tg.Icon.String())
		}
		return c.Tag.CreateBulk(b...).Exec(ctx)
	})
	if err != nil {
		return err
	}
	for _, tg := range s.Tags {
		if tg.ParentID == nil {
			continue
		}
		if err := c.Tag.UpdateOneID(toUUID(tg.ID)).SetParentID(toUUID(*tg.ParentID)).Exec(ctx); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// restoreEntities inserta entidades sin padre ni ubicación, sus campos y
// etiquetas, y después enlaza la jerarquía.
func restoreEntities(ctx context.Context, c *gen.Client, g uuid.UUID, s transfer.Snapshot) error {
	err := inChunks(s.Entities, func(chunk []dent.Entity) error {
		b := make([]*gen.EntityCreate, len(chunk))
		for i, e := range chunk {
			e.ParentID, e.LocationID = nil, nil
			b[i] = entityCreate(c, g, toUUID(e.ID), e)
		}
		return c.Entity.CreateBulk(b...).Exec(ctx)
	})
	if err != nil {
		return err
	}
	var fields []*gen.EntityFieldCreate
	for _, e := range s.Entities {
		fields = append(fields, fieldCreates(c, toUUID(e.ID), e.Fields)...)
	}
	if err := inChunks(fields, func(chunk []*gen.EntityFieldCreate) error {
		return c.EntityField.CreateBulk(chunk...).Exec(ctx)
	}); err != nil {
		return err
	}
	for _, e := range s.Entities {
		if e.ParentID == nil && e.LocationID == nil {
			continue
		}
		err := c.Entity.UpdateOneID(toUUID(e.ID)).
			SetNillableParentID(toUUIDPtr(e.ParentID)).SetNillableLocationID(toUUIDPtr(e.LocationID)).Exec(ctx)
		if err != nil {
			return mapErr(err)
		}
	}
	byEntity := map[vo.ID][]uuid.UUID{}
	for _, l := range s.TagLinks {
		byEntity[l.EntityID] = append(byEntity[l.EntityID], toUUID(l.TagID))
	}
	for id, tags := range byEntity {
		if err := c.Entity.UpdateOneID(toUUID(id)).AddTagIDs(tags...).Exec(ctx); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// templateCreate prepara el INSERT de una plantilla de artículo.
func templateCreate(c *gen.Client, g, id uuid.UUID, in taxonomy.EntityTemplate) *gen.EntityTemplateCreate {
	return c.EntityTemplate.Create().
		SetID(id).SetGroupID(g).SetName(in.Name).SetDescription(in.Description).SetNotes(in.Notes).
		SetDefaultQuantity(in.DefaultQuantity).SetDefaultInsured(in.DefaultInsured).
		SetDefaultName(in.DefaultName).SetDefaultDescription(in.DefaultDescription).
		SetDefaultManufacturer(in.DefaultManufacturer).SetDefaultModelNumber(in.DefaultModelNumber).
		SetDefaultLifetimeWarranty(in.DefaultLifetimeWarranty).SetDefaultWarrantyDetails(in.DefaultWarrantyDetails).
		SetIncludeWarrantyFields(in.IncludeWarrantyFields).SetIncludePurchaseFields(in.IncludePurchaseFields).
		SetIncludeSoldFields(in.IncludeSoldFields).SetDefaultTagIds(toUUIDs(unique(in.DefaultTagIDs))).
		SetNillableLocationID(toUUIDPtr(in.DefaultLocationID))
}

// templateFieldCreates prepara los INSERT de los campos de una plantilla.
func templateFieldCreates(c *gen.Client, templateID uuid.UUID, fields []dent.Field) []*gen.TemplateFieldCreate {
	b := make([]*gen.TemplateFieldCreate, len(fields))
	for i, f := range fields {
		b[i] = c.TemplateField.Create().
			SetID(newID(f.ID)).SetEntityTemplateID(templateID).SetName(f.Name).SetDescription(f.Description).
			SetType(templatefield.Type(f.Type)).SetTextValue(f.TextValue).SetNumberValue(f.NumberValue).
			SetBooleanValue(f.BooleanValue).SetNillableTimeValue(timePtr(f.TimeValue))
	}
	return b
}

// restoreTemplates inserta plantillas y sus campos y parchea la plantilla
// por defecto de cada tipo (segunda pasada de la FK circular).
func restoreTemplates(ctx context.Context, c *gen.Client, g uuid.UUID, s transfer.Snapshot) error {
	err := inChunks(s.Templates, func(chunk []taxonomy.EntityTemplate) error {
		b := make([]*gen.EntityTemplateCreate, len(chunk))
		for i, tp := range chunk {
			b[i] = templateCreate(c, g, toUUID(tp.ID), tp)
		}
		return c.EntityTemplate.CreateBulk(b...).Exec(ctx)
	})
	if err != nil {
		return err
	}
	var fields []*gen.TemplateFieldCreate
	for _, tp := range s.Templates {
		fields = append(fields, templateFieldCreates(c, toUUID(tp.ID), tp.Fields)...)
	}
	if err := inChunks(fields, func(chunk []*gen.TemplateFieldCreate) error {
		return c.TemplateField.CreateBulk(chunk...).Exec(ctx)
	}); err != nil {
		return err
	}
	for _, et := range s.EntityTypes {
		if et.DefaultTemplateID == nil {
			continue
		}
		err := c.EntityType.UpdateOneID(toUUID(et.ID)).SetDefaultTemplateID(toUUID(*et.DefaultTemplateID)).Exec(ctx)
		if err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// restoreAttachments inserta primero las miniaturas y después los
// originales que las referencian.
func restoreAttachments(ctx context.Context, c *gen.Client, as []media.Attachment) error {
	thumbs := slices.DeleteFunc(slices.Clone(as), func(a media.Attachment) bool { return a.Type != media.TypeThumbnail })
	origs := slices.DeleteFunc(slices.Clone(as), func(a media.Attachment) bool { return a.Type == media.TypeThumbnail })
	create := func(chunk []media.Attachment) error {
		b := make([]*gen.AttachmentCreate, len(chunk))
		for i, a := range chunk {
			b[i] = c.Attachment.Create().SetID(toUUID(a.ID)).SetNillableEntityID(toUUIDPtr(a.EntityID)).
				SetNillableThumbnailID(toUUIDPtr(a.ThumbnailID)).SetType(attachment.Type(a.Type)).
				SetPrimary(a.Primary).SetTitle(a.Title).SetPath(a.Path).SetMimeType(a.MimeType)
		}
		return c.Attachment.CreateBulk(b...).Exec(ctx)
	}
	if err := inChunks(thumbs, create); err != nil {
		return err
	}
	return inChunks(origs, create)
}

// restoreRest inserta mantenimientos y plantillas de etiquetas.
func restoreRest(ctx context.Context, c *gen.Client, g uuid.UUID, s transfer.Snapshot) error {
	err := inChunks(s.Maintenance, func(chunk []maintenance.Entry) error {
		b := make([]*gen.MaintenanceEntryCreate, len(chunk))
		for i, m := range chunk {
			b[i] = c.MaintenanceEntry.Create().SetID(toUUID(m.ID)).SetEntityID(toUUID(m.EntityID)).
				SetNillableDate(dateToPtr(m.Date)).SetNillableScheduledDate(dateToPtr(m.ScheduledDate)).
				SetName(m.Name).SetDescription(m.Description).SetCost(m.Cost)
		}
		return c.MaintenanceEntry.CreateBulk(b...).Exec(ctx)
	})
	if err != nil {
		return err
	}
	return inChunks(s.LabelTemplates, func(chunk []labeling.LabelTemplate) error {
		b := make([]*gen.LabelTemplateCreate, len(chunk))
		for i, l := range chunk {
			sheet, err := sheetJSON(l.SheetLayout)
			if err != nil {
				return err
			}
			b[i] = c.LabelTemplate.Create().
				SetID(toUUID(l.ID)).SetGroupID(g).SetOwnerID(toUUID(l.OwnerID)).SetName(l.Name).
				SetDescription(l.Description).SetWidth(l.Width).SetHeight(l.Height).SetPreset(l.Preset).
				SetIsShared(l.IsShared).SetCanvasData(canvasJSON(l.CanvasData)).SetOutputFormat(string(l.OutputFormat)).
				SetDpi(l.DPI).SetSheetLayout(sheet).SetOffsetX(l.OffsetX).SetOffsetY(l.OffsetY)
		}
		return c.LabelTemplate.CreateBulk(b...).Exec(ctx)
	})
}
