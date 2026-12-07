// Package usecases implementa los casos de uso de la capa de aplicación.
// Solo depende del dominio, de los puertos y de los DTOs.
package usecases

import (
	"context"
	"fmt"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// GroupBootstrap crea los datos iniciales de una colección nueva: los tipos
// "Item" y "Location", 8 ubicaciones y 6 etiquetas, en una sola transacción.
type GroupBootstrap struct {
	uow         out.UnitOfWork
	types       out.EntityTypeRepository
	entities    out.EntityRepository
	tags        out.TagRepository
	autoAssetID bool
}

var _ in.GroupBootstrapper = (*GroupBootstrap)(nil)

// NewGroupBootstrap crea el caso de uso. autoAssetID refleja
// BRAVOHOME_OPTIONS_AUTO_INCREMENT_ASSET_ID.
func NewGroupBootstrap(uow out.UnitOfWork, types out.EntityTypeRepository, entities out.EntityRepository, tags out.TagRepository, autoAssetID bool) *GroupBootstrap {
	return &GroupBootstrap{uow: uow, types: types, entities: entities, tags: tags, autoAssetID: autoAssetID}
}

// Bootstrap inicializa la colección. Es atómico: si algo falla no queda nada.
func (b *GroupBootstrap) Bootstrap(ctx context.Context, tenant vo.TenantID) error {
	if tenant.IsZero() {
		return fmt.Errorf("bootstrap: %w", errTenantRequired)
	}
	return b.uow.WithinTx(ctx, func(ctx context.Context) error {
		var locationType entity.EntityType
		for _, t := range entity.DefaultEntityTypes(tenant) {
			if err := t.Validate(); err != nil {
				return err
			}
			created, err := b.types.Create(ctx, tenant, t)
			if err != nil {
				return fmt.Errorf("bootstrap: entity type %q: %w", t.Name, err)
			}
			if created.IsLocation {
				locationType = created
			}
		}
		for _, name := range entity.DefaultLocationNames {
			e := entity.Entity{ID: vo.NewID(), GroupID: tenant, TypeID: locationType.ID, Name: name, Quantity: 1}
			if b.autoAssetID {
				next, err := b.entities.NextAssetID(ctx, tenant)
				if err != nil {
					return err
				}
				e.AssetID = next
			}
			if err := e.Validate(); err != nil {
				return err
			}
			if _, err := b.entities.Create(ctx, tenant, e); err != nil {
				return fmt.Errorf("bootstrap: location %q: %w", name, err)
			}
		}
		for _, name := range taxonomy.DefaultTagNames {
			t := taxonomy.Tag{ID: vo.NewID(), GroupID: tenant, Name: name}
			if err := t.Validate(); err != nil {
				return err
			}
			if _, err := b.tags.Create(ctx, tenant, t); err != nil {
				return fmt.Errorf("bootstrap: tag %q: %w", name, err)
			}
		}
		return nil
	})
}
