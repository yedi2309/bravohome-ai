package usecases

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// ActionsUseCase implementa in.ActionsUseCase: las acciones de mantenimiento
// de la colección (UC18), incluida la destrucción del inventario.
type ActionsUseCase struct {
	d    *CollectionDeps
	m    *MediaDeps
	opts MediaOptions
	auto bool
}

var _ in.ActionsUseCase = (*ActionsUseCase)(nil)

// NewActionsUseCase crea el caso de uso.
func NewActionsUseCase(d *CollectionDeps, m *MediaDeps, copts CollectionOptions, opts MediaOptions) (*ActionsUseCase, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	if err := m.check(); err != nil {
		return nil, err
	}
	if d.Attachments == nil {
		return nil, errIncomplete
	}
	opts.defaults()
	return &ActionsUseCase{d: d, m: m, opts: opts, auto: copts.AutoIncrementAssetID}, nil
}

// ensureAssetIDs asigna Asset ID correlativos a las entidades sin él.
func (d *CollectionDeps) ensureAssetIDs(ctx context.Context, tenant vo.TenantID) (int, error) {
	n := 0
	err := d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		ids, err := d.Entities.EntitiesWithoutAssetID(ctx, tenant)
		if err != nil {
			return err
		}
		for _, id := range ids {
			next, err := d.Entities.NextAssetID(ctx, tenant)
			if err != nil {
				return err
			}
			if err := d.Entities.SetAssetID(ctx, tenant, id, next); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// EnsureAssetIDs rellena los Asset ID que falten.
func (uc *ActionsUseCase) EnsureAssetIDs(ctx context.Context, actor dto.Actor) (dto.ActionResult, error) {
	if err := memberOf(actor); err != nil {
		return dto.ActionResult{}, err
	}
	n, err := uc.d.ensureAssetIDs(ctx, actor.Tenant)
	if err != nil {
		return dto.ActionResult{}, err
	}
	if n > 0 {
		uc.d.publish(actor.Tenant, out.TopicEntityMutation)
	}
	return dto.ActionResult{Completed: n}, nil
}

// ZeroItemTimeFields deja a medianoche las fechas que tengan hora.
func (uc *ActionsUseCase) ZeroItemTimeFields(ctx context.Context, actor dto.Actor) (dto.ActionResult, error) {
	if err := memberOf(actor); err != nil {
		return dto.ActionResult{}, err
	}
	n, err := uc.d.Entities.NormalizeDates(ctx, actor.Tenant)
	if err != nil {
		return dto.ActionResult{}, err
	}
	if n > 0 {
		uc.d.publish(actor.Tenant, out.TopicEntityMutation)
	}
	return dto.ActionResult{Completed: n}, nil
}

// newImportRef genera una referencia de importación aleatoria.
func newImportRef() string { return strings.ReplaceAll(vo.NewID().String(), "-", "")[:16] }

// EnsureImportRefs asigna import_ref a las entidades que no lo tienen, para
// que la exportación CSV pueda reimportarse con parent_import_ref.
func (uc *ActionsUseCase) EnsureImportRefs(ctx context.Context, actor dto.Actor) (dto.ActionResult, error) {
	if err := memberOf(actor); err != nil {
		return dto.ActionResult{}, err
	}
	n := 0
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		all, err := uc.d.loadAllEntities(ctx, actor.Tenant)
		if err != nil {
			return err
		}
		for _, e := range all {
			if e.ImportRef != "" {
				continue
			}
			e.ImportRef = newImportRef()
			if _, err := uc.d.Entities.Update(ctx, actor.Tenant, e); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err != nil {
		return dto.ActionResult{}, err
	}
	if n > 0 {
		uc.d.publish(actor.Tenant, out.TopicEntityMutation)
	}
	return dto.ActionResult{Completed: n}, nil
}

// SetPrimaryPhotos marca como principal la primera foto de cada entidad que
// tenga fotos pero ninguna principal.
func (uc *ActionsUseCase) SetPrimaryPhotos(ctx context.Context, actor dto.Actor) (dto.ActionResult, error) {
	if err := memberOf(actor); err != nil {
		return dto.ActionResult{}, err
	}
	n := 0
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		all, err := uc.d.loadAllEntities(ctx, actor.Tenant)
		if err != nil {
			return err
		}
		for _, e := range all {
			as, err := uc.d.Attachments.ListByEntity(ctx, actor.Tenant, e.ID)
			if err != nil {
				return err
			}
			p := media.PickPrimary(as)
			if p == nil || hasPrimary(as) {
				continue
			}
			if err := uc.d.Attachments.SetPrimary(ctx, actor.Tenant, e.ID, *p); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err != nil {
		return dto.ActionResult{}, err
	}
	if n > 0 {
		uc.d.publish(actor.Tenant, out.TopicEntityMutation)
	}
	return dto.ActionResult{Completed: n}, nil
}

func hasPrimary(as []media.Attachment) bool {
	for _, a := range as {
		if a.Primary && a.Type == media.TypePhoto {
			return true
		}
	}
	return false
}

// CreateMissingThumbnails encola la miniatura de cada imagen que no la tenga.
func (uc *ActionsUseCase) CreateMissingThumbnails(ctx context.Context, actor dto.Actor) (dto.ActionResult, error) {
	if err := memberOf(actor); err != nil {
		return dto.ActionResult{}, err
	}
	if !uc.opts.Thumbnails || uc.m.Queue == nil || uc.m.Images == nil {
		return dto.ActionResult{}, ErrFeatureUnavailable
	}
	missing, err := uc.d.Attachments.MissingThumbnails(ctx, actor.Tenant)
	if err != nil {
		return dto.ActionResult{}, err
	}
	n := 0
	for _, a := range missing {
		if a.EntityID == nil {
			continue
		}
		payload, _ := json.Marshal(dto.ThumbnailJob{Tenant: actor.Tenant.ID(), EntityID: *a.EntityID, AttachmentID: a.ID})
		if err := uc.m.Queue.Enqueue(ctx, out.QueueThumbnails, payload); err != nil {
			return dto.ActionResult{Completed: n}, err
		}
		n++
	}
	return dto.ActionResult{Completed: n}, nil
}

// WipeInventory borra todos los artículos y, según las opciones, las
// ubicaciones, etiquetas y mantenimientos (MITRE T1485). Exige propietario
// (además de ownerMW), está bloqueado en demo, borra los blobs que quedan sin
// referencia y emite el evento de auditoría inventory.wiped.
func (uc *ActionsUseCase) WipeInventory(ctx context.Context, actor dto.Actor, opts dto.WipeOptions) (dto.ActionResult, error) {
	if err := memberOf(actor); err != nil {
		return dto.ActionResult{}, err
	}
	if err := actor.RequireOwner(); err != nil {
		uc.auditWipe(ctx, actor, out.OutcomeDenied, opts, 0)
		return dto.ActionResult{}, err
	}
	if uc.opts.Demo {
		uc.auditWipe(ctx, actor, out.OutcomeDenied, opts, 0)
		return dto.ActionResult{}, domain.ErrForbidden
	}
	var n int
	err := collectGarbage(ctx, uc.m.Blobs, uc.d.Attachments, actor.Tenant, func() error {
		var err error
		n, err = uc.d.Entities.WipeInventory(ctx, actor.Tenant, opts)
		return err
	})
	if err != nil {
		uc.auditWipe(ctx, actor, out.OutcomeFailure, opts, 0)
		return dto.ActionResult{}, err
	}
	uc.auditWipe(ctx, actor, out.OutcomeSuccess, opts, n)
	uc.d.publish(actor.Tenant, out.TopicEntityMutation, out.TopicLocationMutation)
	if opts.WipeTags {
		uc.d.publish(actor.Tenant, out.TopicTagMutation)
	}
	return dto.ActionResult{Completed: n}, nil
}

func (uc *ActionsUseCase) auditWipe(ctx context.Context, actor dto.Actor, outcome out.Outcome, opts dto.WipeOptions, n int) {
	if uc.d.Audit == nil {
		return
	}
	b := func(v bool) string {
		if v {
			return "true"
		}
		return "false"
	}
	uc.d.Audit.Record(ctx, out.AuditRecord{
		Event: out.AuditInventoryWiped, Actor: &actor.UserID, Tenant: &actor.Tenant, Outcome: outcome, At: uc.d.Clock.Now(),
		Detail: map[string]string{
			"wipeTags": b(opts.WipeTags), "wipeLocations": b(opts.WipeLocations),
			"wipeMaintenance": b(opts.WipeMaintenance), "deleted": strconv.Itoa(n),
		},
	})
}
