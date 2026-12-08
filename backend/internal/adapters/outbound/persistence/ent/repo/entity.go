package repo

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/attachment"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entityfield"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entitytype"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/maintenanceentry"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/predicate"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/tag"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	dent "github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	"github.com/yedi2309/bravohome-ai/backend/internal/shared"
)

// maxHierarchyDepth acota el CTE recursivo ante datos corruptos.
const maxHierarchyDepth = 64

type entityRepo struct{ *base }

var _ out.EntityRepository = (*entityRepo)(nil)

// --- Mapeo --------------------------------------------------------------------

func toField(f *gen.EntityField) dent.Field {
	return dent.Field{
		ID: fromUUID(f.ID), Name: f.Name, Description: f.Description, Type: dent.FieldType(f.Type),
		TextValue: f.TextValue, NumberValue: f.NumberValue, BooleanValue: f.BooleanValue,
		TimeValue: derefTime(f.TimeValue),
	}
}

func toEntity(e *gen.Entity) dent.Entity {
	out := dent.Entity{
		ID:                       fromUUID(e.ID),
		GroupID:                  tenantOf(e.GroupID),
		TypeID:                   fromUUID(e.EntityTypeID),
		ParentID:                 fromUUIDPtr(e.ParentID),
		LocationID:               fromUUIDPtr(e.LocationID),
		Name:                     e.Name,
		Description:              e.Description,
		Icon:                     vo.IconRef(e.Icon),
		ImportRef:                e.ImportRef,
		Notes:                    e.Notes,
		Quantity:                 e.Quantity,
		Insured:                  e.Insured,
		Archived:                 e.Archived,
		AssetID:                  vo.AssetID(e.AssetID),
		SyncChildEntityLocations: e.SyncChildEntityLocations,
		SerialNumber:             e.SerialNumber,
		ModelNumber:              e.ModelNumber,
		Manufacturer:             e.Manufacturer,
		Warranty: dent.Warranty{
			Lifetime: e.LifetimeWarranty, Expires: dateFromPtr(e.WarrantyExpires), Details: e.WarrantyDetails,
		},
		Purchase: dent.Purchase{Date: dateFromPtr(e.PurchaseDate), From: e.PurchaseFrom, Price: e.PurchasePrice},
		Sale: dent.Sale{
			Date: dateFromPtr(e.SoldDate), To: e.SoldTo, Price: e.SoldPrice, Notes: e.SoldNotes,
		},
		CreatedAt: e.CreatedAt,
		UpdatedAt: e.UpdatedAt,
	}
	for _, f := range e.Edges.Fields {
		out.Fields = append(out.Fields, toField(f))
	}
	slices.SortFunc(out.Fields, func(a, b dent.Field) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

func toNode(e *gen.Entity) dent.Node {
	n := dent.Node{ID: fromUUID(e.ID), ParentID: fromUUIDPtr(e.ParentID), LocationID: fromUUIDPtr(e.LocationID)}
	if e.Edges.EntityType != nil {
		n.IsLocation = e.Edges.EntityType.IsLocation
	}
	return n
}

// --- Lectura ------------------------------------------------------------------

func (r *entityRepo) FindByID(ctx context.Context, t vo.TenantID, id vo.ID) (dent.Entity, error) {
	g, err := gid(t)
	if err != nil {
		return dent.Entity{}, err
	}
	e, err := r.c(ctx).Entity.Query().Where(entity.ID(toUUID(id)), entity.GroupID(g)).WithFields().Only(ctx)
	if err != nil {
		return dent.Entity{}, mapErr(err)
	}
	return toEntity(e), nil
}

func (r *entityRepo) FindByAssetID(ctx context.Context, t vo.TenantID, asset vo.AssetID) ([]dent.Entity, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).Entity.Query().
		Where(entity.GroupID(g), entity.AssetID(asset.Int64())).
		WithFields().Order(gen.Asc(entity.FieldName)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	return mapEntities(rows), nil
}

func (r *entityRepo) FindByImportRef(ctx context.Context, t vo.TenantID, ref string) (dent.Entity, error) {
	g, err := gid(t)
	if err != nil {
		return dent.Entity{}, err
	}
	e, err := r.c(ctx).Entity.Query().
		Where(entity.GroupID(g), entity.ImportRef(ref)).WithFields().First(ctx)
	if err != nil {
		return dent.Entity{}, mapErr(err)
	}
	return toEntity(e), nil
}

func mapEntities(rows []*gen.Entity) []dent.Entity {
	out := make([]dent.Entity, len(rows))
	for i, e := range rows {
		out[i] = toEntity(e)
	}
	return out
}

// --- Escritura ----------------------------------------------------------------

// checkRefs verifica que tipo, padre y ubicación pertenecen a la colección.
func checkRefs(ctx context.Context, c *gen.Client, g uuid.UUID, e dent.Entity) error {
	if err := checkEntityType(ctx, c, g, e.TypeID); err != nil {
		return err
	}
	if err := checkEntities(ctx, c, g, "parentId", optional(e.ParentID)...); err != nil {
		return err
	}
	return checkEntities(ctx, c, g, "locationId", optional(e.LocationID)...)
}

func (r *entityRepo) Create(ctx context.Context, t vo.TenantID, e dent.Entity) (dent.Entity, error) {
	g, err := gid(t)
	if err != nil {
		return dent.Entity{}, err
	}
	id := newID(e.ID)
	err = r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := checkRefs(ctx, c, g, e); err != nil {
			return err
		}
		err := entityCreate(c, g, id, e).Exec(ctx)
		if err != nil {
			return mapErr(err)
		}
		return replaceFields(ctx, c, id, e.Fields)
	})
	if err != nil {
		return dent.Entity{}, err
	}
	return r.FindByID(ctx, t, fromUUID(id))
}

// entityCreate prepara el INSERT de una entidad (sin campos personalizados).
func entityCreate(c *gen.Client, g, id uuid.UUID, e dent.Entity) *gen.EntityCreate {
	return c.Entity.Create().
		SetID(id).
		SetGroupID(g).
		SetEntityTypeID(toUUID(e.TypeID)).
		SetNillableParentID(toUUIDPtr(e.ParentID)).
		SetNillableLocationID(toUUIDPtr(e.LocationID)).
		SetName(e.Name).
		SetDescription(e.Description).
		SetIcon(e.Icon.String()).
		SetImportRef(e.ImportRef).
		SetNotes(e.Notes).
		SetQuantity(e.Quantity).
		SetInsured(e.Insured).
		SetArchived(e.Archived).
		SetAssetID(e.AssetID.Int64()).
		SetSyncChildEntityLocations(e.SyncChildEntityLocations).
		SetSerialNumber(e.SerialNumber).
		SetModelNumber(e.ModelNumber).
		SetManufacturer(e.Manufacturer).
		SetLifetimeWarranty(e.Warranty.Lifetime).
		SetNillableWarrantyExpires(dateToPtr(e.Warranty.Expires)).
		SetWarrantyDetails(e.Warranty.Details).
		SetNillablePurchaseDate(dateToPtr(e.Purchase.Date)).
		SetPurchaseFrom(e.Purchase.From).
		SetPurchasePrice(e.Purchase.Price).
		SetNillableSoldDate(dateToPtr(e.Sale.Date)).
		SetSoldTo(e.Sale.To).
		SetSoldPrice(e.Sale.Price).
		SetSoldNotes(e.Sale.Notes)
}

// fieldCreates prepara los INSERT de los campos personalizados de una entidad.
func fieldCreates(c *gen.Client, entityID uuid.UUID, fields []dent.Field) []*gen.EntityFieldCreate {
	builders := make([]*gen.EntityFieldCreate, len(fields))
	for i, f := range fields {
		builders[i] = c.EntityField.Create().
			SetID(newID(f.ID)).
			SetEntityID(entityID).
			SetName(f.Name).
			SetDescription(f.Description).
			SetType(entityfield.Type(f.Type)).
			SetTextValue(f.TextValue).
			SetNumberValue(f.NumberValue).
			SetBooleanValue(f.BooleanValue).
			SetNillableTimeValue(timePtr(f.TimeValue))
	}
	return builders
}

func replaceFields(ctx context.Context, c *gen.Client, entityID uuid.UUID, fields []dent.Field) error {
	if _, err := c.EntityField.Delete().Where(entityfield.EntityID(entityID)).Exec(ctx); err != nil {
		return mapErr(err)
	}
	if len(fields) == 0 {
		return nil
	}
	return mapErr(c.EntityField.CreateBulk(fieldCreates(c, entityID, fields)...).Exec(ctx))
}

func (r *entityRepo) Update(ctx context.Context, t vo.TenantID, e dent.Entity) (dent.Entity, error) {
	g, err := gid(t)
	if err != nil {
		return dent.Entity{}, err
	}
	id := toUUID(e.ID)
	err = r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := checkRefs(ctx, c, g, e); err != nil {
			return err
		}
		upd := c.Entity.UpdateOneID(id).Where(entity.GroupID(g)).
			SetEntityTypeID(toUUID(e.TypeID)).
			SetName(e.Name).
			SetDescription(e.Description).
			SetIcon(e.Icon.String()).
			SetImportRef(e.ImportRef).
			SetNotes(e.Notes).
			SetQuantity(e.Quantity).
			SetInsured(e.Insured).
			SetArchived(e.Archived).
			SetAssetID(e.AssetID.Int64()).
			SetSyncChildEntityLocations(e.SyncChildEntityLocations).
			SetSerialNumber(e.SerialNumber).
			SetModelNumber(e.ModelNumber).
			SetManufacturer(e.Manufacturer).
			SetLifetimeWarranty(e.Warranty.Lifetime).
			SetWarrantyDetails(e.Warranty.Details).
			SetPurchaseFrom(e.Purchase.From).
			SetPurchasePrice(e.Purchase.Price).
			SetSoldTo(e.Sale.To).
			SetSoldPrice(e.Sale.Price).
			SetSoldNotes(e.Sale.Notes)
		if e.ParentID != nil {
			upd.SetParentID(toUUID(*e.ParentID))
		} else {
			upd.ClearParentID()
		}
		if e.LocationID != nil {
			upd.SetLocationID(toUUID(*e.LocationID))
		} else {
			upd.ClearLocationID()
		}
		if d := dateToPtr(e.Warranty.Expires); d != nil {
			upd.SetWarrantyExpires(*d)
		} else {
			upd.ClearWarrantyExpires()
		}
		if d := dateToPtr(e.Purchase.Date); d != nil {
			upd.SetPurchaseDate(*d)
		} else {
			upd.ClearPurchaseDate()
		}
		if d := dateToPtr(e.Sale.Date); d != nil {
			upd.SetSoldDate(*d)
		} else {
			upd.ClearSoldDate()
		}
		if err := upd.Exec(ctx); err != nil {
			return mapErr(err)
		}
		return replaceFields(ctx, c, id, e.Fields)
	})
	if err != nil {
		return dent.Entity{}, err
	}
	return r.FindByID(ctx, t, e.ID)
}

func (r *entityRepo) Delete(ctx context.Context, t vo.TenantID, id vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := affected(c.Entity.Delete().Where(entity.ID(toUUID(id)), entity.GroupID(g)).Exec(ctx)); err != nil {
			return err
		}
		return purgeOrphanThumbnails(ctx, c)
	})
}

// purgeOrphanThumbnails borra las miniaturas cuyo original ya no existe (al
// borrar una entidad sus adjuntos caen en cascada, pero las miniaturas no
// tienen entidad).
func purgeOrphanThumbnails(ctx context.Context, c *gen.Client) error {
	_, err := c.Attachment.Delete().
		Where(attachment.TypeEQ(attachment.TypeThumbnail), attachment.Not(attachment.HasOriginal())).Exec(ctx)
	return mapErr(err)
}

// --- Búsqueda y listados --------------------------------------------------------

func listPredicates(g uuid.UUID, q dto.EntityQuery, restrictTo []vo.ID) []predicate.Entity {
	ps := []predicate.Entity{entity.GroupID(g)}
	if restrictTo != nil {
		ps = append(ps, entity.IDIn(toUUIDs(restrictTo)...))
	}
	if q.AssetID != nil {
		ps = append(ps, entity.AssetID(q.AssetID.Int64()))
	}
	if len(q.TagIDs) > 0 {
		var tp predicate.Entity
		if q.MatchAllTags {
			all := make([]predicate.Entity, len(q.TagIDs))
			for i, id := range q.TagIDs {
				all[i] = entity.HasTagsWith(tag.ID(toUUID(id)))
			}
			tp = entity.And(all...)
		} else {
			tp = entity.HasTagsWith(tag.IDIn(toUUIDs(q.TagIDs)...))
		}
		if q.NegateTags {
			tp = entity.Not(tp)
		}
		ps = append(ps, tp)
	}
	if len(q.ParentIDs) > 0 {
		ids := toUUIDs(q.ParentIDs)
		ps = append(ps, entity.Or(entity.ParentIDIn(ids...), entity.LocationIDIn(ids...)))
	}
	if len(q.EntityTypeIDs) > 0 {
		ps = append(ps, entity.EntityTypeIDIn(toUUIDs(q.EntityTypeIDs)...))
	}
	if q.IsLocation != nil {
		ps = append(ps, entity.HasEntityTypeWith(entitytype.IsLocation(*q.IsLocation)))
	}
	if q.FilterChildren {
		// Oculta los sub-artículos (hijos de otro artículo).
		ps = append(ps, entity.Not(entity.HasParentWith(entity.HasEntityTypeWith(entitytype.IsLocation(false)))))
	}
	photo := entity.HasAttachmentsWith(attachment.TypeEQ(attachment.TypePhoto))
	if q.OnlyWithPhoto {
		ps = append(ps, photo)
	}
	if q.OnlyWithoutPhoto {
		ps = append(ps, entity.Not(photo))
	}
	if !q.IncludeArchived {
		ps = append(ps, entity.Archived(false))
	}
	for _, f := range q.Fields {
		ps = append(ps, entity.HasFieldsWith(entityfield.Name(f.Name), entityfield.TextValue(f.Value)))
	}
	return ps
}

func orderOf(q dto.EntityQuery) []entity.OrderOption {
	field := entity.FieldName
	switch q.OrderBy {
	case dto.OrderByCreatedAt:
		field = entity.FieldCreatedAt
	case dto.OrderByUpdatedAt:
		field = entity.FieldUpdatedAt
	case dto.OrderByAssetID:
		field = entity.FieldAssetID
	}
	if q.Descending {
		return []entity.OrderOption{gen.Desc(field), gen.Desc(entity.FieldID)}
	}
	return []entity.OrderOption{gen.Asc(field), gen.Asc(entity.FieldID)}
}

func (r *entityRepo) List(ctx context.Context, t vo.TenantID, q dto.EntityQuery, restrictTo []vo.ID) (shared.PageResult[dent.Entity], float64, error) {
	g, err := gid(t)
	if err != nil {
		return shared.PageResult[dent.Entity]{}, 0, err
	}
	page := q.Page
	if page.Size == 0 {
		page = shared.NewPage(page.Number, page.Size)
	}
	if restrictTo != nil && len(restrictTo) == 0 {
		return shared.NewPageResult[dent.Entity](nil, page, 0), 0, nil
	}
	base := r.c(ctx).Entity.Query().Where(listPredicates(g, q, restrictTo)...)

	total, err := base.Clone().Count(ctx)
	if err != nil {
		return shared.PageResult[dent.Entity]{}, 0, mapErr(err)
	}
	prices, err := base.Clone().
		Where(entity.Archived(false), entity.SoldDateIsNil(), entity.SoldTo(""), entity.SoldPrice(0)).
		Select(entity.FieldPurchasePrice).Float64s(ctx)
	if err != nil {
		return shared.PageResult[dent.Entity]{}, 0, mapErr(err)
	}
	var totalPrice float64
	for _, p := range prices {
		totalPrice += p
	}
	rows, err := base.Clone().WithFields().
		Order(orderOf(q)...).Limit(page.Size).Offset(page.Offset()).All(ctx)
	if err != nil {
		return shared.PageResult[dent.Entity]{}, 0, mapErr(err)
	}
	return shared.NewPageResult(mapEntities(rows), page, total), totalPrice, nil
}

// --- Jerarquía ------------------------------------------------------------------

// Nodes devuelve la vista de jerarquía de las entidades indicadas, o de toda
// la colección si ids es nil.
func (r *entityRepo) Nodes(ctx context.Context, t vo.TenantID, ids []vo.ID) ([]dent.Node, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	q := r.c(ctx).Entity.Query().Where(entity.GroupID(g)).WithEntityType()
	if ids != nil {
		q = q.Where(entity.IDIn(toUUIDs(ids)...))
	}
	rows, err := q.All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]dent.Node, len(rows))
	for i, e := range rows {
		out[i] = toNode(e)
	}
	return out, nil
}

// Ancestors devuelve los ancestros de id, del padre a la raíz, con un CTE
// recursivo portable (SQLite y PostgreSQL) limitado por profundidad.
func (r *entityRepo) Ancestors(ctx context.Context, t vo.TenantID, id vo.ID) ([]vo.ID, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	const q = `WITH RECURSIVE anc(id, parent_id, depth) AS (
	SELECT id, parent_id, 0 FROM entities WHERE id = ? AND group_id = ?
	UNION ALL
	SELECT e.id, e.parent_id, a.depth + 1
	FROM entities e JOIN anc a ON e.id = a.parent_id
	WHERE e.group_id = ? AND a.depth < ?
)
SELECT id FROM anc WHERE depth > 0 ORDER BY depth`
	rows, err := r.c(ctx).QueryContext(ctx, r.sql(q), toUUID(id), g, g, maxHierarchyDepth)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	var out []vo.ID
	for rows.Next() {
		var u uuid.UUID
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, fromUUID(u))
	}
	return out, rows.Err()
}

func (r *entityRepo) Children(ctx context.Context, t vo.TenantID, parent vo.ID) ([]dent.Node, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).Entity.Query().
		Where(entity.GroupID(g), entity.ParentID(toUUID(parent))).WithEntityType().All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]dent.Node, len(rows))
	for i, e := range rows {
		out[i] = toNode(e)
	}
	return out, nil
}

// Tree construye el árbol de ubicaciones (y artículos si withItems) en una
// sola consulta. Un artículo con override de ubicación cuelga de esa
// ubicación; el resto, de su padre.
func (r *entityRepo) Tree(ctx context.Context, t vo.TenantID, withItems bool) ([]dto.TreeNode, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	q := r.c(ctx).Entity.Query().Where(entity.GroupID(g)).WithEntityType()
	if !withItems {
		q = q.Where(entity.HasEntityTypeWith(entitytype.IsLocation(true)))
	}
	rows, err := q.All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	byID := make(map[uuid.UUID]*gen.Entity, len(rows))
	for _, e := range rows {
		byID[e.ID] = e
	}
	children := make(map[uuid.UUID][]*gen.Entity)
	var roots []*gen.Entity
	for _, e := range rows {
		parent := e.ParentID
		if e.LocationID != nil {
			parent = e.LocationID
		}
		if parent != nil && *parent != e.ID {
			if _, ok := byID[*parent]; ok {
				children[*parent] = append(children[*parent], e)
				continue
			}
		}
		roots = append(roots, e)
	}
	var build func(es []*gen.Entity, depth int) []dto.TreeNode
	build = func(es []*gen.Entity, depth int) []dto.TreeNode {
		slices.SortFunc(es, func(a, b *gen.Entity) int { return cmp.Compare(a.Name, b.Name) })
		out := make([]dto.TreeNode, 0, len(es))
		for _, e := range es {
			n := dto.TreeNode{ID: fromUUID(e.ID), Name: e.Name, Icon: e.Icon, IsLocation: toNode(e).IsLocation}
			if depth < maxHierarchyDepth {
				n.Children = build(children[e.ID], depth+1)
			}
			out = append(out, n)
		}
		return out
	}
	return build(roots, 0), nil
}

func (r *entityRepo) ClearLocationOverride(ctx context.Context, t vo.TenantID, ids []vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	return mapErr(r.c(ctx).Entity.Update().
		Where(entity.GroupID(g), entity.IDIn(toUUIDs(ids)...)).ClearLocationID().Exec(ctx))
}

func (r *entityRepo) CountReferencingAsLocation(ctx context.Context, t vo.TenantID, id vo.ID) (int, error) {
	g, err := gid(t)
	if err != nil {
		return 0, err
	}
	n, err := r.c(ctx).Entity.Query().Where(entity.GroupID(g), entity.LocationID(toUUID(id))).Count(ctx)
	return n, mapErr(err)
}

// --- Etiquetas ----------------------------------------------------------------

func (r *entityRepo) SetTags(ctx context.Context, t vo.TenantID, id vo.ID, tagIDs []vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	tagIDs = unique(tagIDs)
	return r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := checkTags(ctx, c, g, "tagIds", tagIDs...); err != nil {
			return err
		}
		return mapErr(c.Entity.UpdateOneID(toUUID(id)).Where(entity.GroupID(g)).
			ClearTags().AddTagIDs(toUUIDs(tagIDs)...).Exec(ctx))
	})
}

func (r *entityRepo) TagIDs(ctx context.Context, t vo.TenantID, id vo.ID) ([]vo.ID, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	// Se cargan las filas (no IDs()) porque PostgreSQL no admite
	// SELECT DISTINCT id ... ORDER BY name.
	tags, err := r.c(ctx).Entity.Query().Where(entity.ID(toUUID(id)), entity.GroupID(g)).
		QueryTags().Order(gen.Asc(tag.FieldName)).Select(tag.FieldID, tag.FieldName).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]vo.ID, len(tags))
	for i, tg := range tags {
		out[i] = fromUUID(tg.ID)
	}
	return out, nil
}

// TagIDsByEntity carga las etiquetas de varias entidades con una consulta
// de entidades y una de etiquetas (eager loading de Ent).
func (r *entityRepo) TagIDsByEntity(ctx context.Context, t vo.TenantID, ids []vo.ID) (map[vo.ID][]vo.ID, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	out := make(map[vo.ID][]vo.ID)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.c(ctx).Entity.Query().
		Where(entity.GroupID(g), entity.IDIn(toUUIDs(unique(ids))...)).
		WithTags(func(q *gen.TagQuery) { q.Where(tag.GroupID(g)).Order(gen.Asc(tag.FieldName)) }).
		Select(entity.FieldID).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	for _, e := range rows {
		for _, tg := range e.Edges.Tags {
			out[fromUUID(e.ID)] = append(out[fromUUID(e.ID)], fromUUID(tg.ID))
		}
	}
	return out, nil
}

// --- Asset IDs ------------------------------------------------------------------

// NextAssetID devuelve el siguiente Asset ID libre de la colección. Debe
// llamarse dentro de la misma transacción que crea la entidad.
func (r *entityRepo) NextAssetID(ctx context.Context, t vo.TenantID) (vo.AssetID, error) {
	g, err := gid(t)
	if err != nil {
		return 0, err
	}
	last, err := r.c(ctx).Entity.Query().Where(entity.GroupID(g)).
		Order(gen.Desc(entity.FieldAssetID)).Select(entity.FieldAssetID).First(ctx)
	if gen.IsNotFound(err) {
		return 1, nil
	}
	if err != nil {
		return 0, mapErr(err)
	}
	return vo.AssetID(last.AssetID).Next(), nil
}

func (r *entityRepo) EntitiesWithoutAssetID(ctx context.Context, t vo.TenantID) ([]vo.ID, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	ids, err := r.c(ctx).Entity.Query().Where(entity.GroupID(g), entity.AssetID(0)).
		Order(gen.Asc(entity.FieldCreatedAt), gen.Asc(entity.FieldID)).IDs(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	return fromUUIDs(ids), nil
}

func (r *entityRepo) SetAssetID(ctx context.Context, t vo.TenantID, id vo.ID, asset vo.AssetID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return affected(r.c(ctx).Entity.Update().
		Where(entity.ID(toUUID(id)), entity.GroupID(g)).SetAssetID(asset.Int64()).Save(ctx))
}

// --- Campos personalizados ------------------------------------------------------

func (r *entityRepo) FieldNames(ctx context.Context, t vo.TenantID) ([]string, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	names, err := r.c(ctx).EntityField.Query().
		Where(entityfield.HasEntityWith(entity.GroupID(g))).
		Unique(true).Select(entityfield.FieldName).Strings(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func (r *entityRepo) FieldValues(ctx context.Context, t vo.TenantID, field string) ([]string, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	values, err := r.c(ctx).EntityField.Query().
		Where(entityfield.Name(field), entityfield.TextValueNEQ(""), entityfield.HasEntityWith(entity.GroupID(g))).
		Unique(true).Select(entityfield.FieldTextValue).Strings(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	slices.Sort(values)
	return slices.Compact(values), nil
}

// TenantsWithoutAssetID devuelve las colecciones con entidades sin Asset ID.
func (r *entityRepo) TenantsWithoutAssetID(ctx context.Context) ([]vo.TenantID, error) {
	ids, err := r.c(ctx).Entity.Query().Where(entity.AssetID(0)).Unique(true).
		Select(entity.FieldGroupID).Strings(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]vo.TenantID, 0, len(ids))
	for _, s := range ids {
		u, err := uuid.Parse(s)
		if err != nil {
			return nil, err
		}
		out = append(out, tenantOf(u))
	}
	return out, nil
}

// NormalizeDates trunca a medianoche UTC las fechas con hora.
func (r *entityRepo) NormalizeDates(ctx context.Context, t vo.TenantID) (int, error) {
	g, err := gid(t)
	if err != nil {
		return 0, err
	}
	fixed := 0
	err = r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		rows, err := c.Entity.Query().Where(entity.GroupID(g), entity.Or(
			entity.PurchaseDateNotNil(), entity.SoldDateNotNil(), entity.WarrantyExpiresNotNil())).
			Select(entity.FieldID, entity.FieldPurchaseDate, entity.FieldSoldDate, entity.FieldWarrantyExpires).All(ctx)
		if err != nil {
			return mapErr(err)
		}
		for _, e := range rows {
			upd := c.Entity.UpdateOneID(e.ID)
			changed := false
			fix := func(p *time.Time, set func(time.Time) *gen.EntityUpdateOne) {
				if p == nil {
					return
				}
				if d := dateToPtr(vo.DateOf(p.UTC())); d != nil && !d.Equal(*p) {
					set(*d)
					changed = true
				}
			}
			fix(e.PurchaseDate, upd.SetPurchaseDate)
			fix(e.SoldDate, upd.SetSoldDate)
			fix(e.WarrantyExpires, upd.SetWarrantyExpires)
			if !changed {
				continue
			}
			if err := upd.Exec(ctx); err != nil {
				return mapErr(err)
			}
			fixed++
		}
		return nil
	})
	return fixed, err
}

// --- Borrado total --------------------------------------------------------------

// WipeInventory borra los artículos de la colección y, según las opciones,
// las ubicaciones, las etiquetas y los mantenimientos restantes. Devuelve el
// número de entidades borradas.
func (r *entityRepo) WipeInventory(ctx context.Context, t vo.TenantID, opts dto.WipeOptions) (int, error) {
	g, err := gid(t)
	if err != nil {
		return 0, err
	}
	var deleted int
	err = r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		del := c.Entity.Delete().Where(entity.GroupID(g))
		if !opts.WipeLocations {
			del = del.Where(entity.HasEntityTypeWith(entitytype.IsLocation(false)))
		}
		n, err := del.Exec(ctx)
		if err != nil {
			return mapErr(err)
		}
		deleted = n
		if opts.WipeMaintenance {
			if _, err := c.MaintenanceEntry.Delete().
				Where(maintenanceentry.HasEntityWith(entity.GroupID(g))).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		if opts.WipeTags {
			if _, err := c.Tag.Delete().Where(tag.GroupID(g)).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		return purgeOrphanThumbnails(ctx, c)
	})
	return deleted, err
}
