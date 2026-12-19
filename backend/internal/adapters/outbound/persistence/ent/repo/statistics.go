package repo

import (
	"cmp"
	"context"
	"slices"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entitytype"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/predicate"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/tag"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/usergroup"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	dent "github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// statisticsRepo implementa out.StatisticsRepository con consultas de solo
// lectura filtradas por group_id.
type statisticsRepo struct{ *base }

var _ out.StatisticsRepository = (*statisticsRepo)(nil)

// countsTowardValue reproduce entity.CountsTowardValue en SQL: artículo no
// archivado y sin datos de venta.
func countsTowardValue() []predicate.Entity {
	return []predicate.Entity{
		entity.Archived(false), entity.SoldDateIsNil(), entity.SoldTo(""), entity.SoldPrice(0),
		entity.HasEntityTypeWith(entitytype.IsLocation(false)),
	}
}

func (r *statisticsRepo) Totals(ctx context.Context, t vo.TenantID, today vo.DateOnly) (dto.GroupStatistics, error) {
	g, err := gid(t)
	if err != nil {
		return dto.GroupStatistics{}, err
	}
	c := r.c(ctx)
	var s dto.GroupStatistics
	if s.TotalUsers, err = c.UserGroup.Query().Where(usergroup.GroupID(g)).Count(ctx); err != nil {
		return s, mapErr(err)
	}
	items := c.Entity.Query().Where(entity.GroupID(g), entity.HasEntityTypeWith(entitytype.IsLocation(false)))
	if s.TotalItems, err = items.Clone().Count(ctx); err != nil {
		return s, mapErr(err)
	}
	if s.TotalLocations, err = c.Entity.Query().
		Where(entity.GroupID(g), entity.HasEntityTypeWith(entitytype.IsLocation(true))).Count(ctx); err != nil {
		return s, mapErr(err)
	}
	if s.TotalTags, err = c.Tag.Query().Where(tag.GroupID(g)).Count(ctx); err != nil {
		return s, mapErr(err)
	}
	prices, err := c.Entity.Query().Where(append(countsTowardValue(), entity.GroupID(g))...).
		Select(entity.FieldPurchasePrice).Float64s(ctx)
	if err != nil {
		return s, mapErr(err)
	}
	for _, p := range prices {
		s.TotalItemPrice += p
	}
	warranty := entity.LifetimeWarranty(true)
	if !today.IsZero() {
		warranty = entity.Or(warranty, entity.WarrantyExpiresGTE(today.Time()))
	}
	if s.TotalWithWarranty, err = items.Clone().Where(warranty).Count(ctx); err != nil {
		return s, mapErr(err)
	}
	return s, nil
}

func (r *statisticsRepo) Purchases(ctx context.Context, t vo.TenantID, end vo.DateOnly) ([]dto.ValuePoint, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).Entity.Query().
		Where(entity.GroupID(g), entity.HasEntityTypeWith(entitytype.IsLocation(false)),
			entity.PurchaseDateNotNil(), entity.PurchaseDateLTE(end.Time()), entity.PurchasePriceGT(0)).
		Order(gen.Asc(entity.FieldPurchaseDate), gen.Asc(entity.FieldName), gen.Asc(entity.FieldID)).
		Select(entity.FieldID, entity.FieldName, entity.FieldPurchaseDate, entity.FieldPurchasePrice).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]dto.ValuePoint, len(rows))
	for i, e := range rows {
		out[i] = dto.ValuePoint{Date: dateFromPtr(e.PurchaseDate), Value: e.PurchasePrice, Name: e.Name}
	}
	return out, nil
}

// ValueByLocation agrupa por ubicación efectiva (override, padre ubicación
// o ubicación del artículo padre), calculada en memoria con la misma regla
// del dominio que usa el resto de la aplicación.
func (r *statisticsRepo) ValueByLocation(ctx context.Context, t vo.TenantID) ([]dto.OrganizerTotal, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).Entity.Query().Where(entity.GroupID(g)).WithEntityType().
		Select(entity.FieldID, entity.FieldName, entity.FieldParentID, entity.FieldLocationID, entity.FieldEntityTypeID,
			entity.FieldArchived, entity.FieldSoldDate, entity.FieldSoldTo, entity.FieldSoldPrice, entity.FieldPurchasePrice).
		All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	nodes := make(map[vo.ID]dent.Node, len(rows))
	names := make(map[vo.ID]string)
	for _, e := range rows {
		n := toNode(e)
		nodes[n.ID] = n
		if n.IsLocation {
			names[n.ID] = e.Name
		}
	}
	lookup := func(id vo.ID) (dent.Node, bool) { n, ok := nodes[id]; return n, ok }
	totals := make(map[vo.ID]float64)
	counts := make(map[vo.ID]int)
	for _, e := range rows {
		n := nodes[fromUUID(e.ID)]
		if n.IsLocation || e.Archived || e.SoldDate != nil || e.SoldTo != "" || e.SoldPrice > 0 {
			continue
		}
		if loc := dent.ResolveLocation(n.ID, lookup); loc != nil {
			totals[*loc] += e.PurchasePrice
			counts[*loc]++
		}
	}
	out := make([]dto.OrganizerTotal, 0, len(names))
	for id, name := range names {
		out = append(out, dto.OrganizerTotal{ID: id, Name: name, Total: totals[id], Count: counts[id]})
	}
	sortTotals(out)
	return out, nil
}

func (r *statisticsRepo) ValueByTag(ctx context.Context, t vo.TenantID) ([]dto.OrganizerTotal, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	tags, err := r.c(ctx).Tag.Query().Where(tag.GroupID(g)).
		WithEntities(func(q *gen.EntityQuery) {
			q.Where(append(countsTowardValue(), entity.GroupID(g))...).Select(entity.FieldID, entity.FieldPurchasePrice)
		}).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]dto.OrganizerTotal, len(tags))
	for i, tg := range tags {
		var sum float64
		for _, e := range tg.Edges.Entities {
			sum += e.PurchasePrice
		}
		out[i] = dto.OrganizerTotal{ID: fromUUID(tg.ID), Name: tg.Name, Total: sum, Count: len(tg.Edges.Entities)}
	}
	sortTotals(out)
	return out, nil
}

// sortTotals ordena por valor descendente y nombre.
func sortTotals(ts []dto.OrganizerTotal) {
	slices.SortFunc(ts, func(a, b dto.OrganizerTotal) int {
		if c := cmp.Compare(b.Total, a.Total); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
}
