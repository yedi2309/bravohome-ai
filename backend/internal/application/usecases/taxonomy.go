package usecases

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// TaxonomyUseCase implementa in.TaxonomyUseCase: tipos de entidad,
// etiquetas jerárquicas y plantillas de artículos (UC7, UC14, UC15).
type TaxonomyUseCase struct {
	d    *CollectionDeps
	opts CollectionOptions
}

var _ in.TaxonomyUseCase = (*TaxonomyUseCase)(nil)

// NewTaxonomyUseCase crea el caso de uso.
func NewTaxonomyUseCase(d *CollectionDeps, opts CollectionOptions) (*TaxonomyUseCase, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	return &TaxonomyUseCase{d: d, opts: opts}, nil
}

// --- Tipos de entidad ---------------------------------------------------------

func entityTypeOut(t entity.EntityType) dto.EntityTypeOut {
	return dto.EntityTypeOut{
		ID: t.ID, Name: t.Name, Description: t.Description, IsLocation: t.IsLocation,
		Icon: t.Icon.String(), DefaultTemplateID: t.DefaultTemplateID,
	}
}

// EntityTypes lista los tipos de la colección.
func (uc *TaxonomyUseCase) EntityTypes(ctx context.Context, actor dto.Actor) ([]dto.EntityTypeOut, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	types, err := uc.d.EntityTypes.List(ctx, actor.Tenant)
	if err != nil {
		return nil, err
	}
	out := make([]dto.EntityTypeOut, len(types))
	for i, t := range types {
		out[i] = entityTypeOut(t)
	}
	return out, nil
}

// SaveEntityType crea (ID nil) o actualiza un tipo. No se puede cambiar
// is_location de un tipo en uso: rompería el override de ubicación de las
// entidades existentes.
func (uc *TaxonomyUseCase) SaveEntityType(ctx context.Context, actor dto.Actor, cmd dto.EntityTypeCmd) (dto.EntityTypeOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.EntityTypeOut{}, err
	}
	icon, err := vo.ParseIconRef(cmd.Icon)
	if err != nil {
		return dto.EntityTypeOut{}, err
	}
	t := entity.EntityType{
		GroupID: actor.Tenant, Name: strings.TrimSpace(cmd.Name), Description: cmd.Description,
		IsLocation: cmd.IsLocation, Icon: icon, DefaultTemplateID: cmd.DefaultTemplateID,
	}
	if err := t.Validate(); err != nil {
		return dto.EntityTypeOut{}, err
	}
	var saved entity.EntityType
	err = uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		if cmd.ID == nil {
			t.ID = vo.NewID()
			saved, err = uc.d.EntityTypes.Create(ctx, actor.Tenant, t)
			return err
		}
		cur, err := uc.d.EntityTypes.FindByID(ctx, actor.Tenant, *cmd.ID)
		if err != nil {
			return err
		}
		if cur.IsLocation != t.IsLocation {
			n, err := uc.d.EntityTypes.CountEntities(ctx, actor.Tenant, cur.ID)
			if err != nil {
				return err
			}
			if n > 0 {
				return domain.NewValidation("isLocation", "cannot change while the type is in use")
			}
		}
		t.ID = cur.ID
		saved, err = uc.d.EntityTypes.Update(ctx, actor.Tenant, t)
		return err
	})
	if err != nil {
		return dto.EntityTypeOut{}, err
	}
	uc.d.publish(actor.Tenant, out.TopicEntityMutation)
	return entityTypeOut(saved), nil
}

// DeleteEntityType borra un tipo sin entidades (regla Restrict).
func (uc *TaxonomyUseCase) DeleteEntityType(ctx context.Context, actor dto.Actor, id vo.ID) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		t, err := uc.d.EntityTypes.FindByID(ctx, actor.Tenant, id)
		if err != nil {
			return err
		}
		n, err := uc.d.EntityTypes.CountEntities(ctx, actor.Tenant, id)
		if err != nil {
			return err
		}
		if err := t.CanDelete(n); err != nil {
			return err
		}
		return uc.d.EntityTypes.Delete(ctx, actor.Tenant, id)
	})
	if err != nil {
		return err
	}
	uc.d.publish(actor.Tenant, out.TopicEntityMutation)
	return nil
}

// --- Etiquetas ------------------------------------------------------------------

func tagOut(t taxonomy.Tag, count int) dto.TagOut {
	return dto.TagOut{
		ID: t.ID, ParentID: t.ParentID, Name: t.Name, Description: t.Description,
		Color: t.Color, Icon: t.Icon.String(), EntityCount: count,
	}
}

// Tags lista las etiquetas con su número de entidades.
func (uc *TaxonomyUseCase) Tags(ctx context.Context, actor dto.Actor) ([]dto.TagOut, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	tags, err := uc.d.Tags.List(ctx, actor.Tenant)
	if err != nil {
		return nil, err
	}
	counts, err := uc.d.Tags.CountEntities(ctx, actor.Tenant)
	if err != nil {
		return nil, err
	}
	out := make([]dto.TagOut, len(tags))
	for i, t := range tags {
		out[i] = tagOut(t, counts[t.ID])
	}
	return out, nil
}

// Tag devuelve una etiqueta.
func (uc *TaxonomyUseCase) Tag(ctx context.Context, actor dto.Actor, id vo.ID) (dto.TagOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.TagOut{}, err
	}
	t, err := uc.d.Tags.FindByID(ctx, actor.Tenant, id)
	if err != nil {
		return dto.TagOut{}, err
	}
	counts, err := uc.d.Tags.CountEntities(ctx, actor.Tenant)
	if err != nil {
		return dto.TagOut{}, err
	}
	return tagOut(t, counts[id]), nil
}

// SaveTag crea o actualiza una etiqueta aplicando las reglas de jerarquía:
// sin ciclos y como máximo 5 niveles, contando el subárbol que se mueve.
func (uc *TaxonomyUseCase) SaveTag(ctx context.Context, actor dto.Actor, cmd dto.TagCmd) (dto.TagOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.TagOut{}, err
	}
	icon, err := vo.ParseIconRef(cmd.Icon)
	if err != nil {
		return dto.TagOut{}, err
	}
	t := taxonomy.Tag{
		GroupID: actor.Tenant, ParentID: cmd.ParentID, Name: strings.TrimSpace(cmd.Name),
		Description: cmd.Description, Color: cmd.Color, Icon: icon,
	}
	if cmd.ID != nil {
		t.ID = *cmd.ID
	} else {
		t.ID = vo.NewID()
	}
	if err := t.Validate(); err != nil {
		return dto.TagOut{}, err
	}
	var saved taxonomy.Tag
	err = uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		if cmd.ID != nil {
			if _, err := uc.d.Tags.FindByID(ctx, actor.Tenant, t.ID); err != nil {
				return err
			}
		}
		if t.ParentID != nil {
			if _, err := uc.d.Tags.FindByID(ctx, actor.Tenant, *t.ParentID); err != nil {
				if isNotFound(err) {
					return domain.NewValidation("parentId", "references a record that does not exist in this collection")
				}
				return err
			}
			parents, err := uc.d.Tags.ParentMap(ctx, actor.Tenant)
			if err != nil {
				return err
			}
			ancestry := append([]vo.ID{*t.ParentID}, taxonomy.Ancestors(*t.ParentID, parents)...)
			if err := taxonomy.CheckPlacement(t.ID, ancestry, taxonomy.SubtreeHeight(t.ID, parents)); err != nil {
				return err
			}
		}
		var err error
		if cmd.ID == nil {
			saved, err = uc.d.Tags.Create(ctx, actor.Tenant, t)
		} else {
			saved, err = uc.d.Tags.Update(ctx, actor.Tenant, t)
		}
		return err
	})
	if err != nil {
		return dto.TagOut{}, err
	}
	uc.d.publish(actor.Tenant, out.TopicTagMutation)
	return uc.Tag(ctx, actor, saved.ID)
}

// DeleteTag borra una etiqueta; sus hijas pasan a ser raíz.
func (uc *TaxonomyUseCase) DeleteTag(ctx context.Context, actor dto.Actor, id vo.ID) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	if err := uc.d.Tags.Delete(ctx, actor.Tenant, id); err != nil {
		return err
	}
	uc.d.publish(actor.Tenant, out.TopicTagMutation, out.TopicEntityMutation)
	return nil
}

// --- Plantillas -----------------------------------------------------------------

func templateOut(t taxonomy.EntityTemplate) dto.TemplateOut {
	tags := t.DefaultTagIDs
	if tags == nil {
		tags = []vo.ID{}
	}
	return dto.TemplateOut{ID: t.ID, TemplateCmd: dto.TemplateCmd{
		Name: t.Name, Description: t.Description, Notes: t.Notes, DefaultQuantity: t.DefaultQuantity,
		DefaultInsured: t.DefaultInsured, DefaultName: t.DefaultName, DefaultDescription: t.DefaultDescription,
		DefaultManufacturer: t.DefaultManufacturer, DefaultModelNumber: t.DefaultModelNumber,
		DefaultLifetimeWarranty: t.DefaultLifetimeWarranty, DefaultWarrantyDetails: t.DefaultWarrantyDetails,
		IncludeWarrantyFields: t.IncludeWarrantyFields, IncludePurchaseFields: t.IncludePurchaseFields,
		IncludeSoldFields: t.IncludeSoldFields, DefaultTagIDs: tags, DefaultLocationID: t.DefaultLocationID,
		Fields: fieldsOut(t.Fields),
	}}
}

// Templates lista las plantillas por nombre.
func (uc *TaxonomyUseCase) Templates(ctx context.Context, actor dto.Actor) ([]dto.TemplateOut, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	ts, err := uc.d.Templates.List(ctx, actor.Tenant)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(ts, func(a, b taxonomy.EntityTemplate) int { return cmp.Compare(a.Name, b.Name) })
	out := make([]dto.TemplateOut, len(ts))
	for i, t := range ts {
		out[i] = templateOut(t)
	}
	return out, nil
}

// Template devuelve una plantilla.
func (uc *TaxonomyUseCase) Template(ctx context.Context, actor dto.Actor, id vo.ID) (dto.TemplateOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.TemplateOut{}, err
	}
	t, err := uc.d.Templates.FindByID(ctx, actor.Tenant, id)
	if err != nil {
		return dto.TemplateOut{}, err
	}
	return templateOut(t), nil
}

// SaveTemplate crea o actualiza una plantilla. El repositorio comprueba
// que la ubicación y las etiquetas por defecto son de la colección.
func (uc *TaxonomyUseCase) SaveTemplate(ctx context.Context, actor dto.Actor, cmd dto.TemplateCmd) (dto.TemplateOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.TemplateOut{}, err
	}
	t := taxonomy.EntityTemplate{
		GroupID: actor.Tenant, Name: strings.TrimSpace(cmd.Name), Description: cmd.Description, Notes: cmd.Notes,
		DefaultQuantity: cmd.DefaultQuantity, DefaultInsured: cmd.DefaultInsured, DefaultName: cmd.DefaultName,
		DefaultDescription: cmd.DefaultDescription, DefaultManufacturer: cmd.DefaultManufacturer,
		DefaultModelNumber: cmd.DefaultModelNumber, DefaultLifetimeWarranty: cmd.DefaultLifetimeWarranty,
		DefaultWarrantyDetails: cmd.DefaultWarrantyDetails, IncludeWarrantyFields: cmd.IncludeWarrantyFields,
		IncludePurchaseFields: cmd.IncludePurchaseFields, IncludeSoldFields: cmd.IncludeSoldFields,
		DefaultTagIDs: cmd.DefaultTagIDs, DefaultLocationID: cmd.DefaultLocationID, Fields: fieldsIn(cmd.Fields),
	}
	if err := t.Validate(); err != nil {
		return dto.TemplateOut{}, err
	}
	var saved taxonomy.EntityTemplate
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		if t.DefaultLocationID != nil {
			nodes, err := uc.d.Entities.Nodes(ctx, actor.Tenant, []vo.ID{*t.DefaultLocationID})
			if err != nil {
				return err
			}
			if len(nodes) != 1 || !nodes[0].IsLocation {
				return domain.NewValidation("defaultLocationId", "must reference a location of this collection")
			}
		}
		var err error
		if cmd.ID == nil {
			t.ID = vo.NewID()
			saved, err = uc.d.Templates.Create(ctx, actor.Tenant, t)
			return err
		}
		if _, err := uc.d.Templates.FindByID(ctx, actor.Tenant, *cmd.ID); err != nil {
			return err
		}
		t.ID = *cmd.ID
		saved, err = uc.d.Templates.Update(ctx, actor.Tenant, t)
		return err
	})
	if err != nil {
		return dto.TemplateOut{}, err
	}
	return templateOut(saved), nil
}

// DeleteTemplate borra una plantilla.
func (uc *TaxonomyUseCase) DeleteTemplate(ctx context.Context, actor dto.Actor, id vo.ID) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	return uc.d.Templates.Delete(ctx, actor.Tenant, id)
}

// CreateFromTemplate crea un artículo con los valores de una plantilla. Si
// no se indica tipo se usa el tipo cuyo DefaultTemplateID es la plantilla o,
// en su defecto, el primer tipo de artículo.
func (uc *TaxonomyUseCase) CreateFromTemplate(ctx context.Context, actor dto.Actor, cmd dto.CreateFromTemplateCmd) (dto.EntityOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.EntityOut{}, err
	}
	var created entity.Entity
	var isLocation bool
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		tmpl, err := uc.d.Templates.FindByID(ctx, actor.Tenant, cmd.TemplateID)
		if err != nil {
			return err
		}
		typ, err := uc.templateType(ctx, actor.Tenant, tmpl.ID, cmd.EntityTypeID)
		if err != nil {
			return err
		}
		isLocation = typ.IsLocation
		e := tmpl.Instantiate(typ.ID, cmd.Name)
		if cmd.ParentID != nil {
			p := *cmd.ParentID
			e.ParentID = &p
		}
		created, err = uc.d.createEntity(ctx, actor.Tenant, e, tmpl.DefaultTagIDs, uc.opts.AutoIncrementAssetID)
		return err
	})
	if err != nil {
		return dto.EntityOut{}, err
	}
	uc.d.publish(actor.Tenant, entityTopics(isLocation)...)
	ent := EntityUseCase{d: uc.d, opts: uc.opts}
	return ent.out(ctx, actor.Tenant, created)
}

func (uc *TaxonomyUseCase) templateType(ctx context.Context, tenant vo.TenantID, tmplID, requested vo.ID) (entity.EntityType, error) {
	if !requested.IsZero() {
		return uc.d.entityType(ctx, tenant, requested)
	}
	types, err := uc.d.EntityTypes.List(ctx, tenant)
	if err != nil {
		return entity.EntityType{}, err
	}
	var fallback *entity.EntityType
	for i, t := range types {
		if t.DefaultTemplateID != nil && *t.DefaultTemplateID == tmplID {
			return t, nil
		}
		if !t.IsLocation && fallback == nil {
			fallback = &types[i]
		}
	}
	if fallback == nil {
		return entity.EntityType{}, domain.NewValidation("entityTypeId", "is required: the collection has no item type")
	}
	return *fallback, nil
}
