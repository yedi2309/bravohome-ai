package usecases

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// UserUseCase implementa in.UserUseCase (UC4).
type UserUseCase struct {
	d    *IdentityDeps
	opts IdentityOptions
}

var _ in.UserUseCase = (*UserUseCase)(nil)

// NewUserUseCase crea el caso de uso.
func NewUserUseCase(d *IdentityDeps, opts IdentityOptions) (*UserUseCase, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	return &UserUseCase{d: d, opts: opts}, nil
}

// self carga el usuario del actor exigiendo un token con rol user.
func (uc *UserUseCase) self(ctx context.Context, actor dto.Actor) (identity.User, error) {
	if actor.UserID.IsZero() {
		return identity.User{}, unauthorized()
	}
	if err := actor.RequireUserToken(); err != nil {
		return identity.User{}, err
	}
	u, err := uc.d.Users.FindByID(ctx, actor.UserID)
	if isNotFound(err) {
		return identity.User{}, unauthorized()
	}
	return u, err
}

func (uc *UserUseCase) toOut(ctx context.Context, u identity.User) (dto.UserOut, error) {
	groups, err := uc.d.Groups.ListForUser(ctx, u.ID)
	if err != nil {
		return dto.UserOut{}, err
	}
	ids := make([]vo.ID, len(groups))
	for i, g := range groups {
		ids[i] = g.ID
	}
	return dto.UserOut{
		ID: u.ID, Name: u.Name, Email: u.Email.String(), IsSuperuser: u.IsSuperuser, IsOIDC: u.IsOIDC(),
		DefaultGroupID: u.DefaultGroupID, GroupIDs: ids, CreatedAt: u.CreatedAt,
	}, nil
}

// Self devuelve el perfil del usuario autenticado.
func (uc *UserUseCase) Self(ctx context.Context, actor dto.Actor) (dto.UserOut, error) {
	u, err := uc.self(ctx, actor)
	if err != nil {
		return dto.UserOut{}, err
	}
	return uc.toOut(ctx, u)
}

// Update cambia nombre, email y colección por defecto. El email no puede
// coincidir con el de otra cuenta y la colección debe ser propia.
func (uc *UserUseCase) Update(ctx context.Context, actor dto.Actor, cmd dto.UpdateUserCmd) (dto.UserOut, error) {
	if err := cmd.Validate(); err != nil {
		return dto.UserOut{}, err
	}
	email, _ := vo.ParseEmail(cmd.Email)
	var updated identity.User
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		u, err := uc.self(ctx, actor)
		if err != nil {
			return err
		}
		if uc.opts.Demo && email != u.Email {
			return domain.ErrForbidden
		}
		if email != u.Email {
			other, err := uc.d.Users.FindByEmail(ctx, email)
			if err == nil && other.ID != u.ID {
				return domain.ErrConflict
			}
			if err != nil && !isNotFound(err) {
				return err
			}
		}
		if cmd.DefaultGroupID != nil {
			notMine := domain.NewValidation("defaultGroupId", "is not one of your collections")
			t, err := vo.NewTenantID(*cmd.DefaultGroupID)
			if err != nil {
				return notMine
			}
			if _, err := uc.d.Groups.Membership(ctx, t, u.ID); err != nil {
				if isNotFound(err) {
					return notMine
				}
				return err
			}
			gid := *cmd.DefaultGroupID
			u.DefaultGroupID = &gid
		}
		u.Name, u.Email = strings.TrimSpace(cmd.Name), email
		if err := u.Validate(); err != nil {
			return err
		}
		updated, err = uc.d.Users.Update(ctx, u)
		return err
	})
	if err != nil {
		return dto.UserOut{}, err
	}
	uc.publish(actor)
	return uc.toOut(ctx, updated)
}

// Delete elimina la cuenta. Las colecciones de las que es el único miembro
// se eliminan con ella; si es el único propietario de una colección con
// más miembros se rechaza (debe transferir la propiedad antes).
func (uc *UserUseCase) Delete(ctx context.Context, actor dto.Actor) error {
	if uc.opts.Demo {
		return domain.ErrForbidden
	}
	return uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		u, err := uc.self(ctx, actor)
		if err != nil {
			return err
		}
		groups, err := uc.d.Groups.ListForUser(ctx, u.ID)
		if err != nil {
			return err
		}
		var orphan []vo.TenantID
		for _, g := range groups {
			t := g.Tenant()
			members, err := uc.d.Groups.Members(ctx, t)
			if err != nil {
				return err
			}
			if len(members) == 1 {
				orphan = append(orphan, t)
				continue
			}
			m, err := uc.d.Groups.Membership(ctx, t, u.ID)
			if err != nil {
				return err
			}
			if m.IsOwner() {
				owners, err := uc.d.Groups.CountOwners(ctx, t)
				if err != nil {
					return err
				}
				if owners <= 1 {
					return domain.NewValidation("groups", "transfer ownership of shared collections before deleting your account")
				}
			}
		}
		for _, t := range orphan {
			if err := uc.d.Groups.Delete(ctx, t); err != nil {
				return err
			}
			tt := t
			uc.d.audit(ctx, out.AuditGroupDeleted, out.OutcomeSuccess, &u.ID, &tt, map[string]string{"reason": "account_deleted"})
		}
		return uc.d.Users.Delete(ctx, u.ID)
	})
}

// ChangePassword verifica la contraseña actual, fija la nueva y revoca las
// demás sesiones (NIST SP 800-63B).
func (uc *UserUseCase) ChangePassword(ctx context.Context, actor dto.Actor, cmd dto.ChangePasswordCmd) error {
	if uc.opts.Demo {
		return domain.ErrForbidden
	}
	if err := cmd.Validate(); err != nil {
		return err
	}
	u, err := uc.self(ctx, actor)
	if err != nil {
		return err
	}
	if !u.HasLocalPassword() {
		return domain.NewValidation("current", "this account has no local password")
	}
	if err := identity.ValidatePassword(cmd.New, u.Email.String(), u.Name); err != nil {
		return err
	}
	ok, err := uc.d.Hasher.Verify(u.PasswordHash, cmd.Current)
	if err != nil || !ok {
		uc.d.audit(ctx, out.AuditPasswordReset, out.OutcomeFailure, &u.ID, nil, map[string]string{"method": "change", "reason": "wrong_current"})
		return domain.NewValidation("current", "is incorrect")
	}
	hash, err := uc.d.Hasher.Hash(cmd.New)
	if err != nil {
		return err
	}
	var keep []vo.ID
	if !actor.ViaAPIKey {
		keep = []vo.ID{actor.TokenID}
	}
	err = uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		if err := uc.d.Users.UpdatePassword(ctx, u.ID, hash); err != nil {
			return err
		}
		return uc.d.Tokens.DeleteSessionsExcept(ctx, u.ID, keep)
	})
	if err != nil {
		return err
	}
	uc.d.audit(ctx, out.AuditPasswordReset, out.OutcomeSuccess, &u.ID, nil, map[string]string{"method": "change"})
	return nil
}

// Settings devuelve el JSON de preferencias ("{}" si no hay).
func (uc *UserUseCase) Settings(ctx context.Context, actor dto.Actor) ([]byte, error) {
	u, err := uc.self(ctx, actor)
	if err != nil {
		return nil, err
	}
	if s := bytes.TrimSpace(u.Settings); len(s) == 0 || bytes.Equal(s, []byte("null")) {
		return []byte("{}"), nil
	}
	return u.Settings, nil
}

// SaveSettings guarda las preferencias: un objeto JSON de hasta 64 KiB.
// Publica user.mutation para que las demás pestañas se sincronicen.
func (uc *UserUseCase) SaveSettings(ctx context.Context, actor dto.Actor, raw []byte) error {
	if len(raw) > identity.MaxSettingsBytes {
		return domain.NewValidation("settings", "exceeds 64 KiB")
	}
	trimmed := bytes.TrimSpace(raw)
	var obj map[string]json.RawMessage
	if len(trimmed) == 0 || trimmed[0] != '{' || json.Unmarshal(trimmed, &obj) != nil {
		return domain.NewValidation("settings", "must be a JSON object")
	}
	u, err := uc.self(ctx, actor)
	if err != nil {
		return err
	}
	if err := uc.d.Users.UpdateSettings(ctx, u.ID, trimmed); err != nil {
		return err
	}
	uc.publish(actor)
	return nil
}

func (uc *UserUseCase) publish(actor dto.Actor) {
	if uc.d.Events == nil || actor.Tenant.IsZero() {
		return
	}
	uid := actor.UserID
	uc.d.Events.Publish(out.Event{Topic: out.TopicUserMutation, Tenant: actor.Tenant, UserID: &uid})
}

// ListAPIKeys lista las claves sin el secreto.
func (uc *UserUseCase) ListAPIKeys(ctx context.Context, actor dto.Actor) ([]dto.APIKeyOut, error) {
	u, err := uc.self(ctx, actor)
	if err != nil {
		return nil, err
	}
	keys, err := uc.d.APIKeys.ListByUser(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	res := make([]dto.APIKeyOut, len(keys))
	for i, k := range keys {
		res[i] = apiKeyOut(k)
	}
	return res, nil
}

func apiKeyOut(k identity.APIKey) dto.APIKeyOut {
	return dto.APIKeyOut{ID: k.ID, Name: k.Name, ExpiresAt: k.ExpiresAt, LastUsedAt: k.LastUsedAt, CreatedAt: k.CreatedAt}
}

// CreateAPIKey emite una clave "bh_..." (TTL por defecto 30 días). El secreto
// solo se devuelve aquí. Una API key no puede crear otras (evita
// persistencia tras el robo de una clave, MITRE T1098).
func (uc *UserUseCase) CreateAPIKey(ctx context.Context, actor dto.Actor, cmd dto.CreateAPIKeyCmd) (dto.APIKeyCreated, error) {
	if actor.ViaAPIKey {
		return dto.APIKeyCreated{}, domain.ErrForbidden
	}
	now := uc.d.now()
	if err := cmd.Validate(now); err != nil {
		return dto.APIKeyCreated{}, err
	}
	u, err := uc.self(ctx, actor)
	if err != nil {
		return dto.APIKeyCreated{}, err
	}
	exp := now.Add(identity.DefaultAPIKeyTTL)
	if cmd.ExpiresAt != nil {
		exp = cmd.ExpiresAt.UTC()
	}
	plain, hash, err := uc.d.Secrets.NewAPIKey()
	if err != nil {
		return dto.APIKeyCreated{}, err
	}
	k := identity.APIKey{ID: vo.NewID(), UserID: u.ID, Name: strings.TrimSpace(cmd.Name), TokenHash: hash, ExpiresAt: &exp, CreatedAt: now}
	if err := k.Validate(); err != nil {
		return dto.APIKeyCreated{}, err
	}
	if err := uc.d.APIKeys.Create(ctx, k); err != nil {
		return dto.APIKeyCreated{}, err
	}
	uc.d.audit(ctx, out.AuditAPIKeyCreate, out.OutcomeSuccess, &u.ID, nil, map[string]string{"resourceId": k.ID.String()})
	return dto.APIKeyCreated{APIKeyOut: apiKeyOut(k), Token: plain}, nil
}

// RevokeAPIKey elimina una clave propia.
func (uc *UserUseCase) RevokeAPIKey(ctx context.Context, actor dto.Actor, id vo.ID) error {
	u, err := uc.self(ctx, actor)
	if err != nil {
		return err
	}
	if err := uc.d.APIKeys.Delete(ctx, u.ID, id); err != nil {
		return err
	}
	uc.d.audit(ctx, out.AuditAPIKeyRevoke, out.OutcomeSuccess, &u.ID, nil, map[string]string{"resourceId": id.String()})
	return nil
}
