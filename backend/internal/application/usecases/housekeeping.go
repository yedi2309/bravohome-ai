package usecases

import (
	"context"
	"errors"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// HousekeepingUseCase implementa in.HousekeepingUseCase: las purgas diarias
// del scheduler y la asignación de Asset IDs al arrancar.
type HousekeepingUseCase struct {
	tokens      out.TokenRepository
	invitations out.InvitationRepository
	d           *CollectionDeps
	transfer    *TransferUseCase
	auto        bool
}

var _ in.HousekeepingUseCase = (*HousekeepingUseCase)(nil)

// NewHousekeepingUseCase crea el caso de uso.
func NewHousekeepingUseCase(tokens out.TokenRepository, invitations out.InvitationRepository, d *CollectionDeps, transfer *TransferUseCase, copts CollectionOptions) (*HousekeepingUseCase, error) {
	if tokens == nil || invitations == nil || transfer == nil {
		return nil, errIncomplete
	}
	if err := d.check(); err != nil {
		return nil, err
	}
	return &HousekeepingUseCase{tokens: tokens, invitations: invitations, d: d, transfer: transfer, auto: copts.AutoIncrementAssetID}, nil
}

// EnsureAllAssetIDs rellena los Asset ID que falten en todas las colecciones
// (solo con BRAVOHOME_OPTIONS_AUTO_INCREMENT_ASSET_ID=true).
func (h *HousekeepingUseCase) EnsureAllAssetIDs(ctx context.Context) (int, error) {
	if !h.auto {
		return 0, nil
	}
	tenants, err := h.d.Entities.TenantsWithoutAssetID(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, t := range tenants {
		n, err := h.d.ensureAssetIDs(ctx, t)
		if err != nil {
			return total, err
		}
		if n > 0 {
			h.d.publish(t, out.TopicEntityMutation)
		}
		total += n
	}
	return total, nil
}

// PurgeExpiredTokens borra las sesiones caducadas.
func (h *HousekeepingUseCase) PurgeExpiredTokens(ctx context.Context, now time.Time) (int, error) {
	return h.tokens.PurgeExpiredSessions(ctx, now)
}

// PurgeExpiredResets borra los tokens de restablecimiento caducados o usados.
func (h *HousekeepingUseCase) PurgeExpiredResets(ctx context.Context, now time.Time) (int, error) {
	return h.tokens.PurgeExpiredResets(ctx, now)
}

// PurgeExpiredInvitations borra las invitaciones caducadas o agotadas.
func (h *HousekeepingUseCase) PurgeExpiredInvitations(ctx context.Context, now time.Time) (int, error) {
	return h.invitations.PurgeExpired(ctx, now)
}

// PurgeStaleExports borra los trabajos terminados hace más de 7 días y sus
// artefactos. Un fallo no detiene el resto.
func (h *HousekeepingUseCase) PurgeStaleExports(ctx context.Context, now time.Time) (int, error) {
	jobs, err := h.transfer.m.Exports.Purgeable(ctx, now)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, j := range jobs {
		if !j.Purgeable(now) {
			continue
		}
		if err := h.transfer.purgeJob(ctx, j); err != nil {
			errs = append(errs, err)
			continue
		}
		h.d.publish(j.GroupID, h.transfer.topic(j.Kind))
		n++
	}
	return n, errors.Join(errs...)
}
