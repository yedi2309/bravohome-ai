package repo

import (
	"context"

	"github.com/google/uuid"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entitytemplate"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entitytype"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/tag"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Comprobaciones de referencias cruzadas: impiden enlazar filas de otra
// colección aunque el atacante conozca su UUID (OWASP API1).

func checkEntities(ctx context.Context, c *gen.Client, g uuid.UUID, field string, ids ...vo.ID) error {
	ids = unique(ids)
	if len(ids) == 0 {
		return nil
	}
	n, err := c.Entity.Query().Where(entity.GroupID(g), entity.IDIn(toUUIDs(ids)...)).Count(ctx)
	if err != nil {
		return mapErr(err)
	}
	if n != len(ids) {
		return errReference(field)
	}
	return nil
}

func checkEntityType(ctx context.Context, c *gen.Client, g uuid.UUID, id vo.ID) error {
	ok, err := c.EntityType.Query().Where(entitytype.GroupID(g), entitytype.ID(toUUID(id))).Exist(ctx)
	if err != nil {
		return mapErr(err)
	}
	if !ok {
		return errReference("entityTypeId")
	}
	return nil
}

func checkTags(ctx context.Context, c *gen.Client, g uuid.UUID, field string, ids ...vo.ID) error {
	ids = unique(ids)
	if len(ids) == 0 {
		return nil
	}
	n, err := c.Tag.Query().Where(tag.GroupID(g), tag.IDIn(toUUIDs(ids)...)).Count(ctx)
	if err != nil {
		return mapErr(err)
	}
	if n != len(ids) {
		return errReference(field)
	}
	return nil
}

func checkTemplate(ctx context.Context, c *gen.Client, g uuid.UUID, id *vo.ID) error {
	if id == nil {
		return nil
	}
	ok, err := c.EntityTemplate.Query().Where(entitytemplate.GroupID(g), entitytemplate.ID(toUUID(*id))).Exist(ctx)
	if err != nil {
		return mapErr(err)
	}
	if !ok {
		return errReference("defaultTemplateId")
	}
	return nil
}

func optional(p *vo.ID) []vo.ID {
	if p == nil {
		return nil
	}
	return []vo.ID{*p}
}
