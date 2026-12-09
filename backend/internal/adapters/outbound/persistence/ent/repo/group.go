package repo

import (
	"context"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/entitytype"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/group"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/groupinvitationtoken"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/user"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/usergroup"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// --- Colecciones --------------------------------------------------------------

type groupRepo struct{ *base }

var _ out.GroupRepository = (*groupRepo)(nil)

func toGroup(g *gen.Group) identity.Group {
	return identity.Group{
		ID: fromUUID(g.ID), Name: g.Name, Currency: vo.CurrencyCode(g.Currency),
		CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}
}

func toMembership(m *gen.UserGroup) identity.Membership {
	return identity.Membership{
		UserID: fromUUID(m.UserID), GroupID: tenantOf(m.GroupID), Role: vo.MembershipRole(m.Role),
	}
}

func (r *groupRepo) Create(ctx context.Context, in identity.Group, owner vo.ID) (identity.Group, error) {
	var created *gen.Group
	err := r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		g, err := c.Group.Create().
			SetID(newID(in.ID)).
			SetName(in.Name).
			SetCurrency(string(in.Currency)).
			Save(ctx)
		if err != nil {
			return mapErr(err)
		}
		created = g
		return mapErr(c.UserGroup.Create().
			SetUserID(toUUID(owner)).SetGroupID(g.ID).SetRole(usergroup.RoleOwner).Exec(ctx))
	})
	if err != nil {
		return identity.Group{}, err
	}
	return toGroup(created), nil
}

func (r *groupRepo) Get(ctx context.Context, t vo.TenantID) (identity.Group, error) {
	g, err := gid(t)
	if err != nil {
		return identity.Group{}, err
	}
	row, err := r.c(ctx).Group.Get(ctx, g)
	if err != nil {
		return identity.Group{}, mapErr(err)
	}
	return toGroup(row), nil
}

func (r *groupRepo) Update(ctx context.Context, t vo.TenantID, in identity.Group) (identity.Group, error) {
	g, err := gid(t)
	if err != nil {
		return identity.Group{}, err
	}
	row, err := r.c(ctx).Group.UpdateOneID(g).SetName(in.Name).SetCurrency(string(in.Currency)).Save(ctx)
	if err != nil {
		return identity.Group{}, mapErr(err)
	}
	return toGroup(row), nil
}

// Delete borra la colección y todo su contenido (cascada en la base de
// datos) y limpia la colección por defecto de los usuarios que la tenían.
func (r *groupRepo) Delete(ctx context.Context, t vo.TenantID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		if err := c.User.Update().Where(user.DefaultGroupID(g)).ClearDefaultGroupID().Exec(ctx); err != nil {
			return mapErr(err)
		}
		return mapErr(c.Group.DeleteOneID(g).Exec(ctx))
	})
}

func (r *groupRepo) ListForUser(ctx context.Context, userID vo.ID) ([]identity.Group, error) {
	rows, err := r.c(ctx).Group.Query().
		Where(group.HasUsersWith(user.ID(toUUID(userID)))).
		Order(gen.Asc(group.FieldName)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]identity.Group, len(rows))
	for i, g := range rows {
		out[i] = toGroup(g)
	}
	return out, nil
}

func (r *groupRepo) Membership(ctx context.Context, t vo.TenantID, userID vo.ID) (identity.Membership, error) {
	g, err := gid(t)
	if err != nil {
		return identity.Membership{}, err
	}
	m, err := r.c(ctx).UserGroup.Query().
		Where(usergroup.GroupID(g), usergroup.UserID(toUUID(userID))).Only(ctx)
	if err != nil {
		return identity.Membership{}, mapErr(err)
	}
	return toMembership(m), nil
}

func (r *groupRepo) Members(ctx context.Context, t vo.TenantID) ([]identity.Membership, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).UserGroup.Query().Where(usergroup.GroupID(g)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]identity.Membership, len(rows))
	for i, m := range rows {
		out[i] = toMembership(m)
	}
	return out, nil
}

func (r *groupRepo) AddMember(ctx context.Context, m identity.Membership) error {
	g, err := gid(m.GroupID)
	if err != nil {
		return err
	}
	return mapErr(r.c(ctx).UserGroup.Create().
		SetUserID(toUUID(m.UserID)).SetGroupID(g).SetRole(usergroup.Role(m.Role)).Exec(ctx))
}

func (r *groupRepo) RemoveMember(ctx context.Context, t vo.TenantID, userID vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return affected(r.c(ctx).UserGroup.Delete().
		Where(usergroup.GroupID(g), usergroup.UserID(toUUID(userID))).Exec(ctx))
}

func (r *groupRepo) CountOwners(ctx context.Context, t vo.TenantID) (int, error) {
	g, err := gid(t)
	if err != nil {
		return 0, err
	}
	n, err := r.c(ctx).UserGroup.Query().
		Where(usergroup.GroupID(g), usergroup.RoleEQ(usergroup.RoleOwner)).Count(ctx)
	return n, mapErr(err)
}

// HasUserData indica si la colección tiene artículos (las ubicaciones y
// etiquetas por defecto no cuentan): una importación ZIP exige que no haya.
func (r *groupRepo) HasUserData(ctx context.Context, t vo.TenantID) (bool, error) {
	g, err := gid(t)
	if err != nil {
		return false, err
	}
	ok, err := r.c(ctx).Entity.Query().
		Where(entity.GroupID(g), entity.HasEntityTypeWith(entitytype.IsLocation(false))).Exist(ctx)
	return ok, mapErr(err)
}

// --- Invitaciones -------------------------------------------------------------

type invitationRepo struct{ *base }

var _ out.InvitationRepository = (*invitationRepo)(nil)

func toInvitation(i *gen.GroupInvitationToken) identity.Invitation {
	return identity.Invitation{
		ID: fromUUID(i.ID), GroupID: tenantOf(i.GroupID), TokenHash: i.Token,
		ExpiresAt: i.ExpiresAt, Uses: i.Uses,
	}
}

func (r *invitationRepo) Create(ctx context.Context, inv identity.Invitation) error {
	g, err := gid(inv.GroupID)
	if err != nil {
		return err
	}
	return mapErr(r.c(ctx).GroupInvitationToken.Create().
		SetID(newID(inv.ID)).SetGroupID(g).SetToken(inv.TokenHash).
		SetExpiresAt(inv.ExpiresAt).SetUses(inv.Uses).Exec(ctx))
}

func (r *invitationRepo) List(ctx context.Context, t vo.TenantID) ([]identity.Invitation, error) {
	g, err := gid(t)
	if err != nil {
		return nil, err
	}
	rows, err := r.c(ctx).GroupInvitationToken.Query().
		Where(groupinvitationtoken.GroupID(g)).
		Order(gen.Desc(groupinvitationtoken.FieldCreatedAt)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]identity.Invitation, len(rows))
	for i, inv := range rows {
		out[i] = toInvitation(inv)
	}
	return out, nil
}

func (r *invitationRepo) Delete(ctx context.Context, t vo.TenantID, id vo.ID) error {
	g, err := gid(t)
	if err != nil {
		return err
	}
	return affected(r.c(ctx).GroupInvitationToken.Delete().
		Where(groupinvitationtoken.ID(toUUID(id)), groupinvitationtoken.GroupID(g)).Exec(ctx))
}

func (r *invitationRepo) FindByHash(ctx context.Context, hash []byte) (identity.Invitation, error) {
	inv, err := r.c(ctx).GroupInvitationToken.Query().Where(groupinvitationtoken.Token(hash)).Only(ctx)
	if err != nil {
		return identity.Invitation{}, mapErr(err)
	}
	return toInvitation(inv), nil
}

func (r *invitationRepo) Save(ctx context.Context, inv identity.Invitation) error {
	g, err := gid(inv.GroupID)
	if err != nil {
		return err
	}
	return mapErr(r.c(ctx).GroupInvitationToken.UpdateOneID(toUUID(inv.ID)).
		Where(groupinvitationtoken.GroupID(g)).
		SetUses(inv.Uses).SetExpiresAt(inv.ExpiresAt).Exec(ctx))
}

func (r *invitationRepo) PurgeExpired(ctx context.Context, now time.Time) (int, error) {
	n, err := r.c(ctx).GroupInvitationToken.Delete().
		Where(groupinvitationtoken.Or(
			groupinvitationtoken.ExpiresAtLT(now.UTC()),
			groupinvitationtoken.UsesLTE(0),
		)).Exec(ctx)
	return n, mapErr(err)
}
