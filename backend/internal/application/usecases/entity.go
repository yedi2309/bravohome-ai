package usecases

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	"github.com/yedi2309/bravohome-ai/backend/internal/shared"
)

// EntityUseCase implementa in.EntityUseCase: el inventario unificado de
// artículos y ubicaciones (UC5, UC6, UC9).
type EntityUseCase struct {
	d    *CollectionDeps
	opts CollectionOptions
}

var _ in.EntityUseCase = (*EntityUseCase)(nil)

// NewEntityUseCase crea el caso de uso.
func NewEntityUseCase(d *CollectionDeps, opts CollectionOptions) (*EntityUseCase, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	if opts.SearchLimit <= 0 {
		opts.SearchLimit = DefaultSearchLimit
	}
	return &EntityUseCase{d: d, opts: opts}, nil
}

// Search lista entidades con filtros. El texto libre lo resuelve el motor
// de búsqueda (ADR-006) y restringe el listado a sus coincidencias.
func (uc *EntityUseCase) Search(ctx context.Context, actor dto.Actor, q dto.EntityQuery) (dto.EntityListResult, error) {
	if err := memberOf(actor); err != nil {
		return dto.EntityListResult{}, err
	}
	var restrict []vo.ID
	if q.Text != "" {
		ids, err := uc.d.Search.Search(ctx, actor.Tenant, q.Text, uc.opts.SearchLimit)
		if err != nil {
			return dto.EntityListResult{}, err
		}
		restrict = append([]vo.ID{}, ids...)
	}
	page, total, err := uc.d.Entities.List(ctx, actor.Tenant, q, restrict)
	if err != nil {
		return dto.EntityListResult{}, err
	}
	items, err := uc.summaries(ctx, actor.Tenant, page.Items)
	if err != nil {
		return dto.EntityListResult{}, err
	}
	return dto.EntityListResult{
		PageResult: shared.PageResult[dto.EntitySummary]{Items: items, Page: page.Page, PageSize: page.PageSize, Total: page.Total},
		TotalPrice: total,
	}, nil
}

// summaries completa tipo, etiquetas, foto principal y ubicación efectiva de un listado
// con un número fijo de consultas.
func (uc *EntityUseCase) summaries(ctx context.Context, tenant vo.TenantID, es []entity.Entity) ([]dto.EntitySummary, error) {
	out := make([]dto.EntitySummary, 0, len(es))
	if len(es) == 0 {
		return out, nil
	}
	types, err := uc.d.typeMap(ctx, tenant)
	if err != nil {
		return nil, err
	}
	ids := make([]vo.ID, len(es))
	needsTree := false
	for i, e := range es {
		ids[i] = e.ID
		needsTree = needsTree || e.ParentID != nil || e.LocationID != nil
	}
	tags, err := uc.d.Entities.TagIDsByEntity(ctx, tenant, ids)
	if err != nil {
		return nil, err
	}
	var photos map[vo.ID][]media.Attachment
	if uc.d.Attachments != nil {
		if photos, err = uc.d.Attachments.PhotosByEntity(ctx, tenant, ids); err != nil {
			return nil, err
		}
	}
	var lookup entity.Lookup
	if needsTree {
		nodes, err := uc.d.Entities.Nodes(ctx, tenant, nil)
		if err != nil {
			return nil, err
		}
		byID := make(map[vo.ID]entity.Node, len(nodes))
		for _, n := range nodes {
			byID[n.ID] = n
		}
		lookup = func(id vo.ID) (entity.Node, bool) { n, ok := byID[id]; return n, ok }
	}
	for _, e := range es {
		var eff *vo.ID
		if lookup != nil {
			eff = entity.ResolveLocation(e.ID, lookup)
		}
		s := toSummary(e, types[e.TypeID].IsLocation, tags[e.ID], eff)
		s.ImageID, s.ThumbnailID = primaryPhoto(photos[e.ID])
		out = append(out, s)
	}
	return out, nil
}

func toSummary(e entity.Entity, isLocation bool, tagIDs []vo.ID, eff *vo.ID) dto.EntitySummary {
	if tagIDs == nil {
		tagIDs = []vo.ID{}
	}
	return dto.EntitySummary{
		ID: e.ID, AssetID: e.AssetID, Name: e.Name, Description: e.Description, Icon: e.Icon.String(),
		IsLocation: isLocation, EntityTypeID: e.TypeID, ParentID: e.ParentID, LocationID: e.LocationID,
		Quantity: e.Quantity, Insured: e.Insured, Archived: e.Archived, PurchasePrice: e.Purchase.Price,
		TagIDs: tagIDs, EffectiveLocID: eff, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
}

// out construye la representación completa de una entidad.
func (uc *EntityUseCase) out(ctx context.Context, tenant vo.TenantID, e entity.Entity) (dto.EntityOut, error) {
	sums, err := uc.summaries(ctx, tenant, []entity.Entity{e})
	if err != nil {
		return dto.EntityOut{}, err
	}
	o := dto.EntityOut{
		EntitySummary: sums[0], ImportRef: e.ImportRef, Notes: e.Notes,
		SyncChildEntityLocations: e.SyncChildEntityLocations, SerialNumber: e.SerialNumber,
		ModelNumber: e.ModelNumber, Manufacturer: e.Manufacturer, LifetimeWarranty: e.Warranty.Lifetime,
		WarrantyExpires: e.Warranty.Expires, WarrantyDetails: e.Warranty.Details, PurchaseDate: e.Purchase.Date,
		PurchaseFrom: e.Purchase.From, SoldDate: e.Sale.Date, SoldTo: e.Sale.To, SoldPrice: e.Sale.Price,
		SoldNotes: e.Sale.Notes, Fields: e.Fields, Attachments: []dto.AttachmentOut{},
	}
	if o.Fields == nil {
		o.Fields = []entity.Field{}
	}
	if uc.d.Attachments != nil {
		as, err := uc.d.Attachments.ListByEntity(ctx, tenant, e.ID)
		if err != nil {
			return dto.EntityOut{}, err
		}
		o.Attachments, o.ImageID, o.ThumbnailID = attachmentsOut(as)
	}
	return o, nil
}

// Get devuelve una entidad de la colección del actor.
func (uc *EntityUseCase) Get(ctx context.Context, actor dto.Actor, id vo.ID) (dto.EntityOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.EntityOut{}, err
	}
	e, err := uc.d.Entities.FindByID(ctx, actor.Tenant, id)
	if err != nil {
		return dto.EntityOut{}, err
	}
	return uc.out(ctx, actor.Tenant, e)
}

// Create crea un artículo o una ubicación. El grupo, el Asset ID y las
// fechas los decide el sistema (anti mass assignment).
func (uc *EntityUseCase) Create(ctx context.Context, actor dto.Actor, cmd dto.EntityCreateCmd) (dto.EntityOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.EntityOut{}, err
	}
	icon, err := vo.ParseIconRef(cmd.Icon)
	if err != nil {
		return dto.EntityOut{}, err
	}
	var created entity.Entity
	var isLocation bool
	err = uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		t, err := uc.d.entityType(ctx, actor.Tenant, cmd.EntityTypeID)
		if err != nil {
			return err
		}
		isLocation = t.IsLocation
		e := entity.Entity{
			GroupID: actor.Tenant, TypeID: t.ID, ParentID: cmd.ParentID, LocationID: cmd.LocationID,
			Name: strings.TrimSpace(cmd.Name), Description: cmd.Description, Icon: icon, Quantity: cmd.Quantity,
			Manufacturer: cmd.Manufacturer, ModelNumber: cmd.ModelNumber,
			Purchase: entity.Purchase{Price: cmd.PurchasePrice, From: cmd.PurchaseFrom},
		}
		created, err = uc.d.createEntity(ctx, actor.Tenant, e, cmd.TagIDs, uc.opts.AutoIncrementAssetID)
		return err
	})
	if err != nil {
		return dto.EntityOut{}, err
	}
	uc.d.publish(actor.Tenant, entityTopics(isLocation)...)
	return uc.out(ctx, actor.Tenant, created)
}

// checkTypeChange impide convertir en artículo una ubicación que otras
// entidades usan como override de ubicación.
func (uc *EntityUseCase) checkTypeChange(ctx context.Context, tenant vo.TenantID, cur entity.Entity, next entity.EntityType) (wasLocation bool, err error) {
	if cur.TypeID == next.ID {
		return next.IsLocation, nil
	}
	old, err := uc.d.EntityTypes.FindByID(ctx, tenant, cur.TypeID)
	if err != nil {
		return false, err
	}
	if old.IsLocation && !next.IsLocation {
		n, err := uc.d.Entities.CountReferencingAsLocation(ctx, tenant, cur.ID)
		if err != nil {
			return false, err
		}
		if n > 0 {
			return true, domain.NewValidation("entityTypeId", "the location is used by other entities and cannot become an item")
		}
	}
	return old.IsLocation, nil
}

// save valida y persiste una entidad modificada, aplica la sincronización
// de ubicaciones de los hijos y sustituye las etiquetas si tagIDs no es nil.
func (uc *EntityUseCase) save(ctx context.Context, tenant vo.TenantID, cur, e entity.Entity, tagIDs *[]vo.ID) (entity.Entity, error) {
	placementChanged := !sameID(cur.ParentID, e.ParentID) || !sameID(cur.LocationID, e.LocationID) || cur.TypeID != e.TypeID
	if placementChanged {
		if err := uc.d.checkPlacement(ctx, tenant, e.ID, e.ParentID, e.LocationID, true); err != nil {
			return entity.Entity{}, err
		}
	}
	if err := e.Validate(); err != nil {
		return entity.Entity{}, err
	}
	updated, err := uc.d.Entities.Update(ctx, tenant, e)
	if err != nil {
		return entity.Entity{}, err
	}
	if tagIDs != nil {
		if err := uc.d.Entities.SetTags(ctx, tenant, e.ID, *tagIDs); err != nil {
			return entity.Entity{}, err
		}
	}
	if updated.SyncChildEntityLocations {
		children, err := uc.d.Entities.Children(ctx, tenant, updated.ID)
		if err != nil {
			return entity.Entity{}, err
		}
		if err := uc.d.Entities.ClearLocationOverride(ctx, tenant, entity.ChildrenToClear(&updated, children)); err != nil {
			return entity.Entity{}, err
		}
	}
	return updated, nil
}

func sameID(a, b *vo.ID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// Update sustituye todos los campos editables (PUT).
func (uc *EntityUseCase) Update(ctx context.Context, actor dto.Actor, cmd dto.EntityUpdateCmd) (dto.EntityOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.EntityOut{}, err
	}
	icon, err := vo.ParseIconRef(cmd.Icon)
	if err != nil {
		return dto.EntityOut{}, err
	}
	var updated entity.Entity
	var topics []bool
	err = uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		cur, err := uc.d.Entities.FindByID(ctx, actor.Tenant, cmd.ID)
		if err != nil {
			return err
		}
		t, err := uc.d.entityType(ctx, actor.Tenant, cmd.EntityTypeID)
		if err != nil {
			return err
		}
		wasLocation, err := uc.checkTypeChange(ctx, actor.Tenant, cur, t)
		if err != nil {
			return err
		}
		topics = []bool{wasLocation, t.IsLocation}
		e := cur
		e.TypeID, e.ParentID, e.LocationID = t.ID, cmd.ParentID, cmd.LocationID
		e.Name, e.Description, e.Icon = strings.TrimSpace(cmd.Name), cmd.Description, icon
		e.ImportRef, e.Notes, e.Quantity = cmd.ImportRef, cmd.Notes, cmd.Quantity
		e.Insured, e.Archived, e.SyncChildEntityLocations = cmd.Insured, cmd.Archived, cmd.SyncChildEntityLocations
		e.SerialNumber, e.ModelNumber, e.Manufacturer = cmd.SerialNumber, cmd.ModelNumber, cmd.Manufacturer
		e.Warranty = entity.Warranty{Lifetime: cmd.LifetimeWarranty, Expires: cmd.WarrantyExpires, Details: cmd.WarrantyDetails}
		e.Purchase = entity.Purchase{Date: cmd.PurchaseDate, From: cmd.PurchaseFrom, Price: cmd.PurchasePrice}
		e.Sale = entity.Sale{Date: cmd.SoldDate, To: cmd.SoldTo, Price: cmd.SoldPrice, Notes: cmd.SoldNotes}
		e.Fields = fieldsIn(cmd.Fields)
		if !cmd.AssetID.IsZero() {
			e.AssetID = cmd.AssetID
		}
		tags := cmd.TagIDs
		if tags == nil {
			tags = []vo.ID{}
		}
		updated, err = uc.save(ctx, actor.Tenant, cur, e, &tags)
		return err
	})
	if err != nil {
		return dto.EntityOut{}, err
	}
	uc.d.publish(actor.Tenant, entityTopics(topics[0] || topics[1])...)
	return uc.out(ctx, actor.Tenant, updated)
}

// Patch modifica solo los campos presentes (cantidad, padre, ubicación,
// etiquetas y archivado), para acciones rápidas y en lote.
func (uc *EntityUseCase) Patch(ctx context.Context, actor dto.Actor, cmd dto.EntityPatchCmd) (dto.EntityOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.EntityOut{}, err
	}
	var updated entity.Entity
	var isLocation bool
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		cur, err := uc.d.Entities.FindByID(ctx, actor.Tenant, cmd.ID)
		if err != nil {
			return err
		}
		t, err := uc.d.EntityTypes.FindByID(ctx, actor.Tenant, cur.TypeID)
		if err != nil {
			return err
		}
		isLocation = t.IsLocation
		e := cur
		if cmd.Quantity != nil {
			e.Quantity = *cmd.Quantity
		}
		if cmd.ParentID != nil {
			e.ParentID = *cmd.ParentID
		}
		if cmd.LocationID != nil {
			e.LocationID = *cmd.LocationID
		}
		if cmd.Archived != nil {
			e.Archived = *cmd.Archived
		}
		updated, err = uc.save(ctx, actor.Tenant, cur, e, cmd.TagIDs)
		return err
	})
	if err != nil {
		return dto.EntityOut{}, err
	}
	uc.d.publish(actor.Tenant, entityTopics(isLocation)...)
	return uc.out(ctx, actor.Tenant, updated)
}

// Delete borra una entidad. Sus hijos quedan sin padre (ON DELETE SET NULL)
// y sus campos, adjuntos y mantenimientos se borran en cascada.
func (uc *EntityUseCase) Delete(ctx context.Context, actor dto.Actor, id vo.ID) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	var isLocation bool
	err := collectGarbage(ctx, uc.d.Blobs, uc.d.Attachments, actor.Tenant, func() error {
		return uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
			cur, err := uc.d.Entities.FindByID(ctx, actor.Tenant, id)
			if err != nil {
				return err
			}
			if t, err := uc.d.EntityTypes.FindByID(ctx, actor.Tenant, cur.TypeID); err == nil {
				isLocation = t.IsLocation
			}
			return uc.d.Entities.Delete(ctx, actor.Tenant, id)
		})
	})
	if err != nil {
		return err
	}
	uc.d.publish(actor.Tenant, entityTopics(isLocation)...)
	return nil
}

// Duplicate copia una entidad con sus etiquetas y, según las opciones, sus
// campos, mantenimientos y adjuntos (los adjuntos comparten el blob, que se
// direcciona por hash de contenido).
func (uc *EntityUseCase) Duplicate(ctx context.Context, actor dto.Actor, cmd dto.DuplicateCmd) (dto.EntityOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.EntityOut{}, err
	}
	if utf8.RuneCountInString(cmd.Options.CopyPrefix) > 64 {
		return dto.EntityOut{}, domain.NewValidation("copyPrefix", "is too long")
	}
	var created entity.Entity
	var isLocation bool
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		src, err := uc.d.Entities.FindByID(ctx, actor.Tenant, cmd.ID)
		if err != nil {
			return err
		}
		if t, err := uc.d.EntityTypes.FindByID(ctx, actor.Tenant, src.TypeID); err == nil {
			isLocation = t.IsLocation
		}
		tags, err := uc.d.Entities.TagIDs(ctx, actor.Tenant, src.ID)
		if err != nil {
			return err
		}
		c := src.Duplicate(cmd.Options)
		created, err = uc.d.createEntity(ctx, actor.Tenant, c, tags, uc.opts.AutoIncrementAssetID)
		if err != nil {
			return err
		}
		if cmd.Options.CopyMaintenance {
			entries, err := uc.d.Maintenance.ListByEntity(ctx, actor.Tenant, src.ID, maintenance.FilterBoth)
			if err != nil {
				return err
			}
			for _, m := range entries {
				m.ID, m.EntityID = vo.NewID(), created.ID
				if _, err := uc.d.Maintenance.Create(ctx, actor.Tenant, m); err != nil {
					return err
				}
			}
		}
		if cmd.Options.CopyAttachments && uc.d.Attachments != nil {
			as, err := uc.d.Attachments.ListByEntity(ctx, actor.Tenant, src.ID)
			if err != nil {
				return err
			}
			for _, a := range as {
				id := created.ID
				a.ID, a.EntityID, a.ThumbnailID = vo.NewID(), &id, nil
				if _, err := uc.d.Attachments.Create(ctx, actor.Tenant, a); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return dto.EntityOut{}, err
	}
	uc.d.publish(actor.Tenant, entityTopics(isLocation)...)
	return uc.out(ctx, actor.Tenant, created)
}

// Path devuelve la miga de pan desde la raíz hasta la entidad.
func (uc *EntityUseCase) Path(ctx context.Context, actor dto.Actor, id vo.ID) ([]dto.PathItem, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	if _, err := uc.d.Entities.FindByID(ctx, actor.Tenant, id); err != nil {
		return nil, err
	}
	anc, err := uc.d.Entities.Ancestors(ctx, actor.Tenant, id)
	if err != nil {
		return nil, err
	}
	ids := make([]vo.ID, 0, len(anc)+1)
	for i := len(anc) - 1; i >= 0; i-- {
		ids = append(ids, anc[i])
	}
	ids = append(ids, id)
	names, err := uc.d.entityNames(ctx, actor.Tenant, ids)
	if err != nil {
		return nil, err
	}
	nodes, err := uc.d.Entities.Nodes(ctx, actor.Tenant, ids)
	if err != nil {
		return nil, err
	}
	isLoc := make(map[vo.ID]bool, len(nodes))
	for _, n := range nodes {
		isLoc[n.ID] = n.IsLocation
	}
	out := make([]dto.PathItem, 0, len(ids))
	for _, pid := range ids {
		out = append(out, dto.PathItem{ID: pid, Name: names[pid], IsLocation: isLoc[pid]})
	}
	return out, nil
}

// Tree devuelve el árbol de ubicaciones (y artículos si withItems).
func (uc *EntityUseCase) Tree(ctx context.Context, actor dto.Actor, withItems bool) ([]dto.TreeNode, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	return uc.d.Entities.Tree(ctx, actor.Tenant, withItems)
}

// ResolveAsset devuelve las entidades con un Asset ID.
func (uc *EntityUseCase) ResolveAsset(ctx context.Context, actor dto.Actor, asset vo.AssetID) ([]dto.EntitySummary, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	if asset.IsZero() {
		return nil, domain.NewValidation("id", "must be a positive asset id")
	}
	es, err := uc.d.Entities.FindByAssetID(ctx, actor.Tenant, asset)
	if err != nil {
		return nil, err
	}
	return uc.summaries(ctx, actor.Tenant, es)
}

// FieldNames lista los nombres de campos personalizados de la colección.
func (uc *EntityUseCase) FieldNames(ctx context.Context, actor dto.Actor) ([]string, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	names, err := uc.d.Entities.FieldNames(ctx, actor.Tenant)
	if names == nil {
		names = []string{}
	}
	return names, err
}

// FieldValues lista los valores distintos de un campo personalizado.
func (uc *EntityUseCase) FieldValues(ctx context.Context, actor dto.Actor, field string) (dto.FieldValues, error) {
	if err := memberOf(actor); err != nil {
		return dto.FieldValues{}, err
	}
	field = strings.TrimSpace(field)
	if field == "" || utf8.RuneCountInString(field) > entity.MaxNameLength {
		return dto.FieldValues{}, domain.NewValidation("field", "is required and must be at most 255 characters")
	}
	values, err := uc.d.Entities.FieldValues(ctx, actor.Tenant, field)
	if err != nil {
		return dto.FieldValues{}, err
	}
	if values == nil {
		values = []string{}
	}
	return dto.FieldValues{Field: field, Values: values}, nil
}
