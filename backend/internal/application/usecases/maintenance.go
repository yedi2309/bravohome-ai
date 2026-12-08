package usecases

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// MaintenanceUseCase implementa in.MaintenanceUseCase: entradas de
// mantenimiento y notifiers Shoutrrr (UC14, UC16).
type MaintenanceUseCase struct {
	d *CollectionDeps
}

var _ in.MaintenanceUseCase = (*MaintenanceUseCase)(nil)

// NewMaintenanceUseCase crea el caso de uso. d.Notify puede ser nil hasta
// que exista el adaptador de envío: entonces la prueba y el envío diario
// devuelven ErrFeatureUnavailable.
func NewMaintenanceUseCase(d *CollectionDeps) (*MaintenanceUseCase, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	return &MaintenanceUseCase{d: d}, nil
}

func maintenanceOut(e maintenance.Entry, entityName string) dto.MaintenanceOut {
	return dto.MaintenanceOut{
		ID: e.ID, EntityID: e.EntityID, EntityName: entityName, Name: e.Name, Description: e.Description,
		Date: e.Date, ScheduledDate: e.ScheduledDate, Cost: e.Cost, Status: e.Status(),
	}
}

// ListForEntity lista el mantenimiento de una entidad de la colección.
func (uc *MaintenanceUseCase) ListForEntity(ctx context.Context, actor dto.Actor, entityID vo.ID, f maintenance.StatusFilter) ([]dto.MaintenanceOut, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	e, err := uc.d.Entities.FindByID(ctx, actor.Tenant, entityID)
	if err != nil {
		return nil, err
	}
	entries, err := uc.d.Maintenance.ListByEntity(ctx, actor.Tenant, entityID, f)
	if err != nil {
		return nil, err
	}
	out := make([]dto.MaintenanceOut, len(entries))
	for i, m := range entries {
		out[i] = maintenanceOut(m, e.Name)
	}
	return out, nil
}

// List lista el mantenimiento de toda la colección.
func (uc *MaintenanceUseCase) List(ctx context.Context, actor dto.Actor, f maintenance.StatusFilter) ([]dto.MaintenanceOut, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	entries, err := uc.d.Maintenance.List(ctx, actor.Tenant, f)
	if err != nil {
		return nil, err
	}
	ids := make([]vo.ID, len(entries))
	for i, m := range entries {
		ids[i] = m.EntityID
	}
	names, err := uc.d.entityNames(ctx, actor.Tenant, ids)
	if err != nil {
		return nil, err
	}
	out := make([]dto.MaintenanceOut, len(entries))
	for i, m := range entries {
		out[i] = maintenanceOut(m, names[m.EntityID])
	}
	return out, nil
}

// Save crea (ID nil, EntityID obligatorio) o actualiza una entrada. Al
// actualizar, la entrada conserva su entidad.
func (uc *MaintenanceUseCase) Save(ctx context.Context, actor dto.Actor, cmd dto.MaintenanceCmd) (dto.MaintenanceOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.MaintenanceOut{}, err
	}
	var saved maintenance.Entry
	var entityName string
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		m := maintenance.Entry{
			EntityID: cmd.EntityID, Name: strings.TrimSpace(cmd.Name), Description: cmd.Description,
			Date: cmd.Date, ScheduledDate: cmd.ScheduledDate, Cost: cmd.Cost,
		}
		if cmd.ID != nil {
			cur, err := uc.d.Maintenance.FindByID(ctx, actor.Tenant, *cmd.ID)
			if err != nil {
				return err
			}
			m.ID, m.EntityID = cur.ID, cur.EntityID
		} else {
			m.ID = vo.NewID()
		}
		e, err := uc.d.Entities.FindByID(ctx, actor.Tenant, m.EntityID)
		if err != nil {
			if isNotFound(err) {
				return domain.NewValidation("entityId", "references a record that does not exist in this collection")
			}
			return err
		}
		entityName = e.Name
		if err := m.Validate(); err != nil {
			return err
		}
		if cmd.ID == nil {
			saved, err = uc.d.Maintenance.Create(ctx, actor.Tenant, m)
		} else {
			saved, err = uc.d.Maintenance.Update(ctx, actor.Tenant, m)
		}
		return err
	})
	if err != nil {
		return dto.MaintenanceOut{}, err
	}
	uc.d.publish(actor.Tenant, out.TopicEntityMutation)
	return maintenanceOut(saved, entityName), nil
}

// Delete borra una entrada.
func (uc *MaintenanceUseCase) Delete(ctx context.Context, actor dto.Actor, id vo.ID) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	if err := uc.d.Maintenance.Delete(ctx, actor.Tenant, id); err != nil {
		return err
	}
	uc.d.publish(actor.Tenant, out.TopicEntityMutation)
	return nil
}

// --- Notifiers ----------------------------------------------------------------

func notifierOut(n maintenance.Notifier) dto.NotifierOut {
	return dto.NotifierOut{ID: n.ID, Name: n.Name, RedactedURL: n.RedactedURL(), IsActive: n.IsActive}
}

// Notifiers lista los notifiers del actor en la colección. La URL nunca se
// devuelve completa: suele llevar credenciales.
func (uc *MaintenanceUseCase) Notifiers(ctx context.Context, actor dto.Actor) ([]dto.NotifierOut, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	ns, err := uc.d.Notifiers.ListByUser(ctx, actor.Tenant, actor.UserID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.NotifierOut, len(ns))
	for i, n := range ns {
		out[i] = notifierOut(n)
	}
	return out, nil
}

// SaveNotifier crea o actualiza un notifier propio. Al actualizar, una URL
// vacía conserva la guardada (el cliente no la conoce).
func (uc *MaintenanceUseCase) SaveNotifier(ctx context.Context, actor dto.Actor, cmd dto.NotifierCmd) (dto.NotifierOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.NotifierOut{}, err
	}
	n := maintenance.Notifier{
		GroupID: actor.Tenant, UserID: actor.UserID, Name: strings.TrimSpace(cmd.Name),
		URL: strings.TrimSpace(cmd.URL), IsActive: cmd.IsActive,
	}
	var saved maintenance.Notifier
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		if cmd.ID == nil {
			n.ID = vo.NewID()
			if err := n.Validate(); err != nil {
				return err
			}
			saved, err = uc.d.Notifiers.Create(ctx, actor.Tenant, n)
			return err
		}
		cur, err := uc.d.Notifiers.FindByID(ctx, actor.Tenant, actor.UserID, *cmd.ID)
		if err != nil {
			return err
		}
		n.ID = cur.ID
		if n.URL == "" {
			n.URL = cur.URL
		}
		if err := n.Validate(); err != nil {
			return err
		}
		saved, err = uc.d.Notifiers.Update(ctx, actor.Tenant, n)
		return err
	})
	if err != nil {
		return dto.NotifierOut{}, err
	}
	return notifierOut(saved), nil
}

// DeleteNotifier borra un notifier propio.
func (uc *MaintenanceUseCase) DeleteNotifier(ctx context.Context, actor dto.Actor, id vo.ID) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	return uc.d.Notifiers.Delete(ctx, actor.Tenant, actor.UserID, id)
}

// TestNotifier envía el mensaje de prueba a una URL. El adaptador aplica la
// guardia SSRF tras resolver DNS.
func (uc *MaintenanceUseCase) TestNotifier(ctx context.Context, actor dto.Actor, url string) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	if uc.d.Notify == nil {
		return ErrFeatureUnavailable
	}
	n := maintenance.Notifier{GroupID: actor.Tenant, UserID: actor.UserID, Name: "test", URL: strings.TrimSpace(url)}
	if err := n.Validate(); err != nil {
		return err
	}
	if err := uc.d.Notify.Send(ctx, n.URL, maintenance.TestMessage); err != nil {
		if errors.Is(err, domain.ErrValidation) {
			return err
		}
		return fmt.Errorf("%w: %w", ErrDeliveryFailed, err)
	}
	return nil
}

// SendDueNotifications avisa, a las 08:00 de la hora local de now, de los
// mantenimientos programados para ese día. Devuelve los mensajes enviados.
// Un fallo de envío no detiene el resto.
func (uc *MaintenanceUseCase) SendDueNotifications(ctx context.Context, now time.Time) (int, error) {
	if uc.d.Notify == nil {
		return 0, ErrFeatureUnavailable
	}
	if now.Hour() != maintenance.NotificationHour {
		return 0, nil
	}
	due, err := uc.d.Maintenance.DueOn(ctx, vo.DateOf(now))
	if err != nil {
		return 0, err
	}
	byTenant := make(map[vo.TenantID][]out.DueMaintenance)
	for _, d := range due {
		byTenant[d.Tenant] = append(byTenant[d.Tenant], d)
	}
	sent := 0
	var firstErr error
	for tenant, entries := range byTenant {
		ns, err := uc.d.Notifiers.ListActive(ctx, tenant)
		if err != nil {
			return sent, err
		}
		for _, d := range entries {
			msg := fmt.Sprintf("BravoHome maintenance due today: %s (%s)", d.Entry.Name, d.EntityName)
			for _, n := range ns {
				if err := uc.d.Notify.Send(ctx, n.URL, msg); err != nil {
					if firstErr == nil {
						firstErr = fmt.Errorf("notifier %s: %w", n.ID, err)
					}
					continue
				}
				sent++
			}
		}
	}
	return sent, firstErr
}
