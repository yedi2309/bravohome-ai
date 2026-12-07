package repo

import (
	"cmp"
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entitytemplate"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entitytype"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/tag"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/templatefield"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	dent "github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// --- Tipos de entidad -----------------------------------------------------------

type entityTypeRepo struct{ *base }

var _ out.EntityTypeRepository = (*entityTypeRepo)(nil)

func toEntityType(t *gen.EntityType) dent.EntityType {
	return dent.EntityType{
		ID: fromUUID(t.ID), GroupID: tenantOf(t.GroupID), Name: t.Name, Description: t.Description,
		IsLocation: t.IsLocation, Icon: vo.IconRef(t.Icon), DefaultTemplateID: fromUUIDPtr(t.DefaultTemplateID),
	}
}

func (r *entityTypeRepo) List(ctx context.Context, t vo.TenantID) ([]dent.EntityType, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).EntityType.Query().Where(entitytype.GroupID(g)).
		Order(gen.Asc(entitytype.FieldIsLocation), gen.Asc(entitytype.FieldName)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]dent.EntityType, len(rows))
	for i, et := range rows {
		out[i] = toEntityType(et)
	}
	return out, nil
}

func (r *entityTypeRepo) FindByID(ctx context.Context, t vo.TenantID, id vo.ID) (dent.EntityType, error) {
	g, err := gid(t)
	if err != nil {
		return dent.EntityType{}, err
	}
	et, err := r.c(ctx).EntityType.Query().Where(entitytype.ID(toUUID(id)), entitytype.GroupID(g)).Only(ctx)
	if err != nil {
		return dent.EntityType{}, mapErr(err)
	}
	return toEntityType(et), nil
}

func (r *entityTypeRepo) Create(ctx context.Context, t vo.TenantID, in dent.EntityType) (dent.EntityType, error) {
	g, err := gid(t)
	if err != nil {
		return dent.EntityType{}, err
	}
	var created *gen.EntityType
	err = r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := checkTemplate(ctx, c, g, in.DefaultTemplateID); err != nil {
			return err
		}
		et, err := c.EntityType.Create().
			SetID(newID(in.ID)).SetGroupID(g).SetName(in.Name).SetDescription(in.Description).
			SetIsLocation(in.IsLocation).SetIcon(in.Icon.String()).
			SetNillableDefaultTemplateID(toUUIDPtr(in.DefaultTemplateID)).Save(ctx)
		created = et
		return mapErr(err)
	})
	if err != nil {
		return dent.EntityType{}, err
	}
	return toEntityType(created), nil
}

func (r *entityTypeRepo) Update(ctx context.Context, t vo.TenantID, in dent.EntityType) (dent.EntityType, error) {
	g, err := gid(t)
	if err != nil {
		return dent.EntityType{}, err
	}
	var updated *gen.EntityType
	err = r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := checkTemplate(ctx, c, g, in.DefaultTemplateID); err != nil {
			return err
		}
		upd := c.EntityType.UpdateOneID(toUUID(in.ID)).Where(entitytype.GroupID(g)).
			SetName(in.Name).SetDescription(in.Description).SetIsLocation(in.IsLocation).SetIcon(in.Icon.String())
		if in.DefaultTemplateID != nil {
			upd.SetDefaultTemplateID(toUUID(*in.DefaultTemplateID))
		} else {
			upd.ClearDefaultTemplateID()
		}
		et, err := upd.Save(ctx)
		updated = et
		return mapErr(err)
	})
	if err != nil {
		return dent.EntityType{}, err
	}
	return toEntityType(updated), nil
}

// Delete borra el tipo. Si tiene entidades, la base de datos lo impide y se
// devuelve domain.ErrConflict.
func (r *entityTypeRepo) Delete(ctx context.Context, t vo.TenantID, id vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return affected(r.c(ctx).EntityType.Delete().
		Where(entitytype.ID(toUUID(id)), entitytype.GroupID(g)).Exec(ctx))
}

func (r *entityTypeRepo) CountEntities(ctx context.Context, t vo.TenantID, id vo.ID) (int, error) {
	g, err := gid(t)
	if err != nil {
		return 0, err
	}
	n, err := r.c(ctx).Entity.Query().
		Where(entity.GroupID(g), entity.EntityTypeID(toUUID(id))).Count(ctx)
	return n, mapErr(err)
}

// --- Etiquetas ----------------------------------------------------------------

type tagRepo struct{ *base }

var _ out.TagRepository = (*tagRepo)(nil)

func toTag(t *gen.Tag) taxonomy.Tag {
	return taxonomy.Tag{
		ID: fromUUID(t.ID), GroupID: tenantOf(t.GroupID), ParentID: fromUUIDPtr(t.ParentID),
		Name: t.Name, Description: t.Description, Color: t.Color, Icon: vo.IconRef(t.Icon),
	}
}

func (r *tagRepo) List(ctx context.Context, t vo.TenantID) ([]taxonomy.Tag, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).Tag.Query().Where(tag.GroupID(g)).Order(gen.Asc(tag.FieldName)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]taxonomy.Tag, len(rows))
	for i, tg := range rows {
		out[i] = toTag(tg)
	}
	return out, nil
}

func (r *tagRepo) FindByID(ctx context.Context, t vo.TenantID, id vo.ID) (taxonomy.Tag, error) {
	g, err := gid(t)
	if err != nil {
		return taxonomy.Tag{}, err
	}
	tg, err := r.c(ctx).Tag.Query().Where(tag.ID(toUUID(id)), tag.GroupID(g)).Only(ctx)
	if err != nil {
		return taxonomy.Tag{}, mapErr(err)
	}
	return toTag(tg), nil
}

func (r *tagRepo) Create(ctx context.Context, t vo.TenantID, in taxonomy.Tag) (taxonomy.Tag, error) {
	g, err := gid(t)
	if err != nil {
		return taxonomy.Tag{}, err
	}
	var created *gen.Tag
	err = r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := checkTags(ctx, c, g, "parentId", optional(in.ParentID)...); err != nil {
			return err
		}
		tg, err := c.Tag.Create().
			SetID(newID(in.ID)).SetGroupID(g).SetName(in.Name).SetDescription(in.Description).
			SetColor(in.Color).SetIcon(in.Icon.String()).SetNillableParentID(toUUIDPtr(in.ParentID)).Save(ctx)
		created = tg
		return mapErr(err)
	})
	if err != nil {
		return taxonomy.Tag{}, err
	}
	return toTag(created), nil
}

func (r *tagRepo) Update(ctx context.Context, t vo.TenantID, in taxonomy.Tag) (taxonomy.Tag, error) {
	g, err := gid(t)
	if err != nil {
		return taxonomy.Tag{}, err
	}
	var updated *gen.Tag
	err = r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := checkTags(ctx, c, g, "parentId", optional(in.ParentID)...); err != nil {
			return err
		}
		upd := c.Tag.UpdateOneID(toUUID(in.ID)).Where(tag.GroupID(g)).
			SetName(in.Name).SetDescription(in.Description).SetColor(in.Color).SetIcon(in.Icon.String())
		if in.ParentID != nil {
			upd.SetParentID(toUUID(*in.ParentID))
		} else {
			upd.ClearParentID()
		}
		tg, err := upd.Save(ctx)
		updated = tg
		return mapErr(err)
	})
	if err != nil {
		return taxonomy.Tag{}, err
	}
	return toTag(updated), nil
}

func (r *tagRepo) Delete(ctx context.Context, t vo.TenantID, id vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return affected(r.c(ctx).Tag.Delete().Where(tag.ID(toUUID(id)), tag.GroupID(g)).Exec(ctx))
}

func (r *tagRepo) ParentMap(ctx context.Context, t vo.TenantID) (map[vo.ID]vo.ID, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).Tag.Query().Where(tag.GroupID(g), tag.ParentIDNotNil()).
		Select(tag.FieldID, tag.FieldParentID).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make(map[vo.ID]vo.ID, len(rows))
	for _, tg := range rows {
		out[fromUUID(tg.ID)] = fromUUID(*tg.ParentID)
	}
	return out, nil
}

func (r *tagRepo) CountEntities(ctx context.Context, t vo.TenantID) (map[vo.ID]int, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	const q = `SELECT te.tag_id, COUNT(*) FROM tag_entities te
JOIN tags t ON t.id = te.tag_id
WHERE t.group_id = ?
GROUP BY te.tag_id`
	rows, err := r.c(ctx).QueryContext(ctx, r.sql(q), g)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[vo.ID]int{}
	for rows.Next() {
		var (
			id uuid.UUID
			n  int
		)
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[fromUUID(id)] = n
	}
	return out, rows.Err()
}

// --- Plantillas de artículos ----------------------------------------------------

type templateRepo struct{ *base }

var _ out.TemplateRepository = (*templateRepo)(nil)

func toTemplate(t *gen.EntityTemplate) taxonomy.EntityTemplate {
	out := taxonomy.EntityTemplate{
		ID: fromUUID(t.ID), GroupID: tenantOf(t.GroupID), Name: t.Name, Description: t.Description,
		Notes: t.Notes, DefaultQuantity: t.DefaultQuantity, DefaultInsured: t.DefaultInsured,
		DefaultName: t.DefaultName, DefaultDescription: t.DefaultDescription,
		DefaultManufacturer: t.DefaultManufacturer, DefaultModelNumber: t.DefaultModelNumber,
		DefaultLifetimeWarranty: t.DefaultLifetimeWarranty, DefaultWarrantyDetails: t.DefaultWarrantyDetails,
		IncludeWarrantyFields: t.IncludeWarrantyFields, IncludePurchaseFields: t.IncludePurchaseFields,
		IncludeSoldFields: t.IncludeSoldFields, DefaultTagIDs: fromUUIDs(t.DefaultTagIds),
		DefaultLocationID: fromUUIDPtr(t.LocationID),
	}
	for _, f := range t.Edges.Fields {
		out.Fields = append(out.Fields, dent.Field{
			ID: fromUUID(f.ID), Name: f.Name, Description: f.Description, Type: dent.FieldType(f.Type),
			TextValue: f.TextValue, NumberValue: f.NumberValue, BooleanValue: f.BooleanValue,
			TimeValue: derefTime(f.TimeValue),
		})
	}
	slices.SortFunc(out.Fields, func(a, b dent.Field) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

func (r *templateRepo) List(ctx context.Context, t vo.TenantID) ([]taxonomy.EntityTemplate, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).EntityTemplate.Query().Where(entitytemplate.GroupID(g)).
		WithFields().Order(gen.Asc(entitytemplate.FieldName)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]taxonomy.EntityTemplate, len(rows))
	for i, tp := range rows {
		out[i] = toTemplate(tp)
	}
	return out, nil
}

func (r *templateRepo) FindByID(ctx context.Context, t vo.TenantID, id vo.ID) (taxonomy.EntityTemplate, error) {
	g, err := gid(t)
	if err != nil {
		return taxonomy.EntityTemplate{}, err
	}
	tp, err := r.c(ctx).EntityTemplate.Query().
		Where(entitytemplate.ID(toUUID(id)), entitytemplate.GroupID(g)).WithFields().Only(ctx)
	if err != nil {
		return taxonomy.EntityTemplate{}, mapErr(err)
	}
	return toTemplate(tp), nil
}

func checkTemplateRefs(ctx context.Context, c *gen.Client, g uuid.UUID, in taxonomy.EntityTemplate) error {
	if err := checkEntities(ctx, c, g, "defaultLocationId", optional(in.DefaultLocationID)...); err != nil {
		return err
	}
	return checkTags(ctx, c, g, "defaultTagIds", in.DefaultTagIDs...)
}

func replaceTemplateFields(ctx context.Context, c *gen.Client, templateID uuid.UUID, fields []dent.Field) error {
	if _, err := c.TemplateField.Delete().Where(templatefield.EntityTemplateID(templateID)).Exec(ctx); err != nil {
		return mapErr(err)
	}
	if len(fields) == 0 {
		return nil
	}
	builders := make([]*gen.TemplateFieldCreate, len(fields))
	for i, f := range fields {
		builders[i] = c.TemplateField.Create().
			SetID(newID(f.ID)).SetEntityTemplateID(templateID).SetName(f.Name).SetDescription(f.Description).
			SetType(templatefield.Type(f.Type)).SetTextValue(f.TextValue).SetNumberValue(f.NumberValue).
			SetBooleanValue(f.BooleanValue).SetNillableTimeValue(timePtr(f.TimeValue))
	}
	return mapErr(c.TemplateField.CreateBulk(builders...).Exec(ctx))
}

func (r *templateRepo) Create(ctx context.Context, t vo.TenantID, in taxonomy.EntityTemplate) (taxonomy.EntityTemplate, error) {
	g, err := gid(t)
	if err != nil {
		return taxonomy.EntityTemplate{}, err
	}
	id := newID(in.ID)
	err = r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := checkTemplateRefs(ctx, c, g, in); err != nil {
			return err
		}
		err := c.EntityTemplate.Create().
			SetID(id).SetGroupID(g).SetName(in.Name).SetDescription(in.Description).SetNotes(in.Notes).
			SetDefaultQuantity(in.DefaultQuantity).SetDefaultInsured(in.DefaultInsured).
			SetDefaultName(in.DefaultName).SetDefaultDescription(in.DefaultDescription).
			SetDefaultManufacturer(in.DefaultManufacturer).SetDefaultModelNumber(in.DefaultModelNumber).
			SetDefaultLifetimeWarranty(in.DefaultLifetimeWarranty).SetDefaultWarrantyDetails(in.DefaultWarrantyDetails).
			SetIncludeWarrantyFields(in.IncludeWarrantyFields).SetIncludePurchaseFields(in.IncludePurchaseFields).
			SetIncludeSoldFields(in.IncludeSoldFields).SetDefaultTagIds(toUUIDs(unique(in.DefaultTagIDs))).
			SetNillableLocationID(toUUIDPtr(in.DefaultLocationID)).Exec(ctx)
		if err != nil {
			return mapErr(err)
		}
		return replaceTemplateFields(ctx, c, id, in.Fields)
	})
	if err != nil {
		return taxonomy.EntityTemplate{}, err
	}
	return r.FindByID(ctx, t, fromUUID(id))
}

func (r *templateRepo) Update(ctx context.Context, t vo.TenantID, in taxonomy.EntityTemplate) (taxonomy.EntityTemplate, error) {
	g, err := gid(t)
	if err != nil {
		return taxonomy.EntityTemplate{}, err
	}
	id := toUUID(in.ID)
	err = r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := checkTemplateRefs(ctx, c, g, in); err != nil {
			return err
		}
		upd := c.EntityTemplate.UpdateOneID(id).Where(entitytemplate.GroupID(g)).
			SetName(in.Name).SetDescription(in.Description).SetNotes(in.Notes).
			SetDefaultQuantity(in.DefaultQuantity).SetDefaultInsured(in.DefaultInsured).
			SetDefaultName(in.DefaultName).SetDefaultDescription(in.DefaultDescription).
			SetDefaultManufacturer(in.DefaultManufacturer).SetDefaultModelNumber(in.DefaultModelNumber).
			SetDefaultLifetimeWarranty(in.DefaultLifetimeWarranty).SetDefaultWarrantyDetails(in.DefaultWarrantyDetails).
			SetIncludeWarrantyFields(in.IncludeWarrantyFields).SetIncludePurchaseFields(in.IncludePurchaseFields).
			SetIncludeSoldFields(in.IncludeSoldFields).SetDefaultTagIds(toUUIDs(unique(in.DefaultTagIDs)))
		if in.DefaultLocationID != nil {
			upd.SetLocationID(toUUID(*in.DefaultLocationID))
		} else {
			upd.ClearLocationID()
		}
		if err := upd.Exec(ctx); err != nil {
			return mapErr(err)
		}
		return replaceTemplateFields(ctx, c, id, in.Fields)
	})
	if err != nil {
		return taxonomy.EntityTemplate{}, err
	}
	return r.FindByID(ctx, t, in.ID)
}

func (r *templateRepo) Delete(ctx context.Context, t vo.TenantID, id vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return affected(r.c(ctx).EntityTemplate.Delete().
		Where(entitytemplate.ID(toUUID(id)), entitytemplate.GroupID(g)).Exec(ctx))
}
