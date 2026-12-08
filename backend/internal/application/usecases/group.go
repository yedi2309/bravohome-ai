package usecases

import (
	"context"
	"errors"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// GroupUseCase implementa in.GroupUseCase: colecciones, miembros,
// invitaciones y estadísticas (UC15, UC16).
type GroupUseCase struct {
	d     *IdentityDeps
	stats out.StatisticsRepository
	opts  IdentityOptions
}

var _ in.GroupUseCase = (*GroupUseCase)(nil)

// NewGroupUseCase crea el caso de uso.
func NewGroupUseCase(d *IdentityDeps, stats out.StatisticsRepository, opts IdentityOptions) (*GroupUseCase, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	if stats == nil {
		return nil, errors.New("usecases: statistics repository is required")
	}
	return &GroupUseCase{d: d, stats: stats, opts: opts}, nil
}

func (uc *GroupUseCase) publish(tenant vo.TenantID) {
	if uc.d.Events != nil {
		uc.d.Events.Publish(out.Event{Topic: out.TopicGroupMutation, Tenant: tenant})
	}
}

func groupOut(g identity.Group, role vo.MembershipRole) dto.GroupOut {
	return dto.GroupOut{ID: g.ID, Name: g.Name, Currency: g.Currency.String(), Role: role, CreatedAt: g.CreatedAt}
}

// ListMine lista todas las colecciones del usuario con su rol.
func (uc *GroupUseCase) ListMine(ctx context.Context, actor dto.Actor) ([]dto.GroupOut, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	groups, err := uc.d.Groups.ListForUser(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.GroupOut, 0, len(groups))
	for _, g := range groups {
		m, err := uc.d.Groups.Membership(ctx, g.Tenant(), actor.UserID)
		if err != nil {
			return nil, err
		}
		out = append(out, groupOut(g, m.Role))
	}
	return out, nil
}

// Create crea una colección con el usuario como propietario y la inicializa
// con los tipos, ubicaciones y etiquetas por defecto.
func (uc *GroupUseCase) Create(ctx context.Context, actor dto.Actor, cmd dto.GroupUpsertCmd) (dto.GroupOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.GroupOut{}, err
	}
	if err := cmd.Validate(); err != nil {
		return dto.GroupOut{}, err
	}
	currency := uc.opts.DefaultCurrency
	if cmd.Currency != "" {
		currency, _ = vo.ParseCurrencyCode(cmd.Currency)
	}
	if currency == "" {
		currency = vo.DefaultCurrency
	}
	g := identity.Group{ID: vo.NewID(), Name: strings.TrimSpace(cmd.Name), Currency: currency}
	if err := g.Validate(); err != nil {
		return dto.GroupOut{}, err
	}
	var created identity.Group
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		created, err = uc.d.Groups.Create(ctx, g, actor.UserID)
		if err != nil {
			return err
		}
		return uc.d.Bootstrap.Bootstrap(ctx, created.Tenant())
	})
	if err != nil {
		return dto.GroupOut{}, err
	}
	return groupOut(created, vo.RoleOwner), nil
}

// Get devuelve la colección activa del actor.
func (uc *GroupUseCase) Get(ctx context.Context, actor dto.Actor) (dto.GroupOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.GroupOut{}, err
	}
	g, err := uc.d.Groups.Get(ctx, actor.Tenant)
	if err != nil {
		return dto.GroupOut{}, err
	}
	return groupOut(g, actor.Role), nil
}

// Update cambia nombre y moneda (solo propietarios).
func (uc *GroupUseCase) Update(ctx context.Context, actor dto.Actor, cmd dto.GroupUpsertCmd) (dto.GroupOut, error) {
	if err := uc.owner(actor); err != nil {
		return dto.GroupOut{}, err
	}
	if err := cmd.Validate(); err != nil {
		return dto.GroupOut{}, err
	}
	var updated identity.Group
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		g, err := uc.d.Groups.Get(ctx, actor.Tenant)
		if err != nil {
			return err
		}
		g.Name = strings.TrimSpace(cmd.Name)
		if cmd.Currency != "" {
			g.Currency, _ = vo.ParseCurrencyCode(cmd.Currency)
		}
		if err := g.Validate(); err != nil {
			return err
		}
		updated, err = uc.d.Groups.Update(ctx, actor.Tenant, g)
		return err
	})
	if err != nil {
		return dto.GroupOut{}, err
	}
	uc.publish(actor.Tenant)
	return groupOut(updated, actor.Role), nil
}

func (uc *GroupUseCase) owner(actor dto.Actor) error {
	if err := actor.RequireOwner(); err != nil {
		return err
	}
	return actor.RequireUserToken()
}

// Delete borra la colección y todo su contenido. Nunca la última colección
// del actor. En la misma transacción reasigna a los demás miembros: quien
// se quede sin colecciones recibe una personal nueva y quien la tuviera por
// defecto pasa a otra de las suyas.
func (uc *GroupUseCase) Delete(ctx context.Context, actor dto.Actor) error {
	if err := uc.owner(actor); err != nil {
		return err
	}
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		mine, err := uc.d.Groups.ListForUser(ctx, actor.UserID)
		if err != nil {
			return err
		}
		self, err := uc.d.Groups.Membership(ctx, actor.Tenant, actor.UserID)
		if err != nil {
			return err
		}
		if err := identity.CheckDeleteGroup(self, len(mine)); err != nil {
			return err
		}
		members, err := uc.d.Groups.Members(ctx, actor.Tenant)
		if err != nil {
			return err
		}
		if err := uc.d.Groups.Delete(ctx, actor.Tenant); err != nil {
			return err
		}
		for _, m := range members {
			if err := uc.rehome(ctx, m.UserID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	uid, tenant := actor.UserID, actor.Tenant
	uc.d.audit(ctx, out.AuditGroupDeleted, out.OutcomeSuccess, &uid, &tenant, nil)
	uc.publish(actor.Tenant)
	return nil
}

// rehome garantiza que un usuario tiene una colección por defecto válida
// tras perder una. Debe llamarse dentro de una transacción.
func (uc *GroupUseCase) rehome(ctx context.Context, userID vo.ID) error {
	u, err := uc.d.Users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	groups, err := uc.d.Groups.ListForUser(ctx, userID)
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		return uc.d.createPersonalGroup(ctx, &u, uc.opts)
	}
	if u.DefaultGroupID != nil {
		for _, g := range groups {
			if g.ID == *u.DefaultGroupID {
				return nil
			}
		}
	}
	gid := groups[0].ID
	u.DefaultGroupID = &gid
	_, err = uc.d.Users.Update(ctx, u)
	return err
}

// Members lista los miembros de la colección.
func (uc *GroupUseCase) Members(ctx context.Context, actor dto.Actor) ([]dto.MemberOut, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	ms, err := uc.d.Groups.Members(ctx, actor.Tenant)
	if err != nil {
		return nil, err
	}
	out := make([]dto.MemberOut, 0, len(ms))
	for _, m := range ms {
		u, err := uc.d.Users.FindByID(ctx, m.UserID)
		if err != nil {
			return nil, err
		}
		out = append(out, dto.MemberOut{UserID: u.ID, Name: u.Name, Email: u.Email.String(), Role: m.Role})
	}
	return out, nil
}

// RemoveMember expulsa a un miembro (solo propietarios, nunca el último
// propietario) y le reasigna una colección por defecto.
func (uc *GroupUseCase) RemoveMember(ctx context.Context, actor dto.Actor, userID vo.ID) error {
	if err := uc.owner(actor); err != nil {
		return err
	}
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		self, err := uc.d.Groups.Membership(ctx, actor.Tenant, actor.UserID)
		if err != nil {
			return err
		}
		target, err := uc.d.Groups.Membership(ctx, actor.Tenant, userID)
		if err != nil {
			return err
		}
		owners, err := uc.d.Groups.CountOwners(ctx, actor.Tenant)
		if err != nil {
			return err
		}
		if err := identity.CheckRemoveMember(self, target, owners); err != nil {
			return err
		}
		if err := uc.d.Groups.RemoveMember(ctx, actor.Tenant, userID); err != nil {
			return err
		}
		return uc.rehome(ctx, userID)
	})
	if err != nil {
		return err
	}
	uid, tenant := actor.UserID, actor.Tenant
	uc.d.audit(ctx, out.AuditMemberRemoved, out.OutcomeSuccess, &uid, &tenant, map[string]string{"member": userID.String()})
	uc.publish(actor.Tenant)
	return nil
}

// Invitations lista las invitaciones vigentes (sin token).
func (uc *GroupUseCase) Invitations(ctx context.Context, actor dto.Actor) ([]dto.InvitationOut, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	invs, err := uc.d.Invitations.List(ctx, actor.Tenant)
	if err != nil {
		return nil, err
	}
	now := uc.d.now()
	out := make([]dto.InvitationOut, 0, len(invs))
	for _, i := range invs {
		if i.Usable(now) {
			out = append(out, dto.InvitationOut{ID: i.ID, ExpiresAt: i.ExpiresAt, Uses: i.Uses})
		}
	}
	return out, nil
}

// CreateInvitation crea una invitación. Solo se guarda el SHA-256 del
// token; el token en claro se devuelve una única vez.
func (uc *GroupUseCase) CreateInvitation(ctx context.Context, actor dto.Actor, cmd dto.CreateInvitationCmd) (dto.InvitationCreated, error) {
	if err := uc.owner(actor); err != nil {
		return dto.InvitationCreated{}, err
	}
	now := uc.d.now()
	if err := cmd.Validate(now); err != nil {
		return dto.InvitationCreated{}, err
	}
	plain, hash, err := uc.d.Secrets.NewSessionToken()
	if err != nil {
		return dto.InvitationCreated{}, err
	}
	inv := identity.Invitation{ID: vo.NewID(), GroupID: actor.Tenant, TokenHash: hash, ExpiresAt: cmd.ExpiresAt.UTC(), Uses: cmd.Uses}
	if err := inv.ValidateNew(now); err != nil {
		return dto.InvitationCreated{}, err
	}
	if err := uc.d.Invitations.Create(ctx, inv); err != nil {
		return dto.InvitationCreated{}, err
	}
	return dto.InvitationCreated{
		InvitationOut: dto.InvitationOut{ID: inv.ID, ExpiresAt: inv.ExpiresAt, Uses: inv.Uses}, Token: plain,
	}, nil
}

// DeleteInvitation revoca una invitación.
func (uc *GroupUseCase) DeleteInvitation(ctx context.Context, actor dto.Actor, id vo.ID) error {
	if err := uc.owner(actor); err != nil {
		return err
	}
	return uc.d.Invitations.Delete(ctx, actor.Tenant, id)
}

// AcceptInvitation une al usuario a la colección de la invitación. Un token
// inexistente, caducado o agotado devuelve el mismo ErrNotFound.
func (uc *GroupUseCase) AcceptInvitation(ctx context.Context, userID vo.ID, token string) (dto.GroupOut, error) {
	if userID.IsZero() {
		return dto.GroupOut{}, unauthorized()
	}
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 512 {
		return dto.GroupOut{}, domain.ErrNotFound
	}
	var g identity.Group
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		inv, err := uc.d.Invitations.FindByHash(ctx, uc.d.Secrets.HashSessionToken(token))
		if err != nil {
			return err
		}
		if _, err := uc.d.Groups.Membership(ctx, inv.GroupID, userID); err == nil {
			return domain.ErrConflict
		} else if !isNotFound(err) {
			return err
		}
		if err := inv.Consume(uc.d.now()); err != nil {
			return err
		}
		if err := uc.d.Invitations.Save(ctx, inv); err != nil {
			return err
		}
		if err := uc.d.Groups.AddMember(ctx, identity.Membership{UserID: userID, GroupID: inv.GroupID, Role: vo.RoleUser}); err != nil {
			return err
		}
		g, err = uc.d.Groups.Get(ctx, inv.GroupID)
		return err
	})
	if err != nil {
		return dto.GroupOut{}, err
	}
	uc.publish(g.Tenant())
	return groupOut(g, vo.RoleUser), nil
}

// Statistics devuelve los totales de la colección.
func (uc *GroupUseCase) Statistics(ctx context.Context, actor dto.Actor) (dto.GroupStatistics, error) {
	if err := memberOf(actor); err != nil {
		return dto.GroupStatistics{}, err
	}
	return uc.stats.Totals(ctx, actor.Tenant, vo.DateOf(uc.d.now()))
}

// MaxStatisticsRangeDays acota el rango de la serie de valor (10 años).
const MaxStatisticsRangeDays = 3660

// PurchasePriceOverTime devuelve el valor de compra acumulado en el rango:
// un punto inicial con lo comprado antes de start y uno por cada compra.
func (uc *GroupUseCase) PurchasePriceOverTime(ctx context.Context, actor dto.Actor, start, end vo.DateOnly) (dto.ValueOverTime, error) {
	if err := memberOf(actor); err != nil {
		return dto.ValueOverTime{}, err
	}
	today := vo.DateOf(uc.d.now())
	if end.IsZero() {
		end = today
	}
	if start.IsZero() {
		start = end.AddDays(-365)
	}
	var v domain.Validator
	v.Check(!start.After(end), "start", "must not be after end")
	v.Check(!start.Before(end.AddDays(-MaxStatisticsRangeDays)), "start", "range is too long")
	if err := v.Err(); err != nil {
		return dto.ValueOverTime{}, err
	}
	purchases, err := uc.stats.Purchases(ctx, actor.Tenant, end)
	if err != nil {
		return dto.ValueOverTime{}, err
	}
	res := dto.ValueOverTime{Start: start, End: end, Points: []dto.ValuePoint{}}
	var acc float64
	i := 0
	for ; i < len(purchases) && purchases[i].Date.Before(start); i++ {
		acc += purchases[i].Value
	}
	res.Points = append(res.Points, dto.ValuePoint{Date: start, Value: acc})
	for ; i < len(purchases); i++ {
		acc += purchases[i].Value
		res.Points = append(res.Points, dto.ValuePoint{Date: purchases[i].Date, Value: acc, Name: purchases[i].Name})
	}
	return res, nil
}

// TotalsByLocation devuelve el valor por ubicación.
func (uc *GroupUseCase) TotalsByLocation(ctx context.Context, actor dto.Actor) ([]dto.OrganizerTotal, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	return uc.stats.ValueByLocation(ctx, actor.Tenant)
}

// TotalsByTag devuelve el valor por etiqueta.
func (uc *GroupUseCase) TotalsByTag(ctx context.Context, actor dto.Actor) ([]dto.OrganizerTotal, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	return uc.stats.ValueByTag(ctx, actor.Tenant)
}
