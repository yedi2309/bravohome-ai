package repo

import (
	"context"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/apikey"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/authroles"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/authtokens"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/passwordresettokens"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen/user"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// --- Usuarios ---------------------------------------------------------------

type userRepo struct{ *base }

var _ out.UserRepository = (*userRepo)(nil)

func toUser(u *gen.User) (identity.User, error) {
	email, err := vo.ParseEmail(u.Email)
	if err != nil {
		return identity.User{}, err
	}
	return identity.User{
		ID:             fromUUID(u.ID),
		Name:           u.Name,
		Email:          email,
		PasswordHash:   u.Password,
		IsSuperuser:    u.IsSuperuser,
		ActivatedOn:    u.ActivatedOn,
		OIDCIssuer:     derefString(u.OidcIssuer),
		OIDCSubject:    derefString(u.OidcSubject),
		DefaultGroupID: fromUUIDPtr(u.DefaultGroupID),
		Settings:       []byte(u.Settings),
		CreatedAt:      u.CreatedAt,
		UpdatedAt:      u.UpdatedAt,
	}, nil
}

func (r *userRepo) one(ctx context.Context, u *gen.User, err error) (identity.User, error) {
	if err != nil {
		return identity.User{}, mapErr(err)
	}
	return toUser(u)
}

func (r *userRepo) FindByID(ctx context.Context, id vo.ID) (identity.User, error) {
	u, err := r.c(ctx).User.Get(ctx, toUUID(id))
	return r.one(ctx, u, err)
}

func (r *userRepo) FindByEmail(ctx context.Context, email vo.Email) (identity.User, error) {
	u, err := r.c(ctx).User.Query().Where(user.Email(email.String())).Only(ctx)
	return r.one(ctx, u, err)
}

func (r *userRepo) FindByOIDC(ctx context.Context, issuer, subject string) (identity.User, error) {
	u, err := r.c(ctx).User.Query().Where(user.OidcIssuer(issuer), user.OidcSubject(subject)).Only(ctx)
	return r.one(ctx, u, err)
}

func (r *userRepo) Create(ctx context.Context, in identity.User) (identity.User, error) {
	u, err := r.c(ctx).User.Create().
		SetID(newID(in.ID)).
		SetName(in.Name).
		SetEmail(in.Email.String()).
		SetPassword(in.PasswordHash).
		SetIsSuperuser(in.IsSuperuser).
		SetNillableActivatedOn(in.ActivatedOn).
		SetNillableOidcIssuer(stringPtr(in.OIDCIssuer)).
		SetNillableOidcSubject(stringPtr(in.OIDCSubject)).
		SetNillableDefaultGroupID(toUUIDPtr(in.DefaultGroupID)).
		SetSettings(in.Settings).
		Save(ctx)
	return r.one(ctx, u, err)
}

func (r *userRepo) Update(ctx context.Context, in identity.User) (identity.User, error) {
	upd := r.c(ctx).User.UpdateOneID(toUUID(in.ID)).
		SetName(in.Name).
		SetEmail(in.Email.String()).
		SetIsSuperuser(in.IsSuperuser).
		SetSettings(in.Settings)
	if in.ActivatedOn != nil {
		upd.SetActivatedOn(*in.ActivatedOn)
	} else {
		upd.ClearActivatedOn()
	}
	if in.DefaultGroupID != nil {
		upd.SetDefaultGroupID(toUUID(*in.DefaultGroupID))
	} else {
		upd.ClearDefaultGroupID()
	}
	if in.IsOIDC() {
		upd.SetOidcIssuer(in.OIDCIssuer).SetOidcSubject(in.OIDCSubject)
	} else {
		upd.ClearOidcIssuer().ClearOidcSubject()
	}
	u, err := upd.Save(ctx)
	return r.one(ctx, u, err)
}

func (r *userRepo) UpdatePassword(ctx context.Context, id vo.ID, hash string) error {
	return mapErr(r.c(ctx).User.UpdateOneID(toUUID(id)).SetPassword(hash).Exec(ctx))
}

func (r *userRepo) UpdateSettings(ctx context.Context, id vo.ID, settings []byte) error {
	if len(settings) > identity.MaxSettingsBytes {
		return domain.NewValidation("settings", "exceeds 64 KiB")
	}
	return mapErr(r.c(ctx).User.UpdateOneID(toUUID(id)).SetSettings(settings).Exec(ctx))
}

func (r *userRepo) Delete(ctx context.Context, id vo.ID) error {
	return mapErr(r.c(ctx).User.DeleteOneID(toUUID(id)).Exec(ctx))
}

func (r *userRepo) Count(ctx context.Context) (int, error) {
	n, err := r.c(ctx).User.Query().Count(ctx)
	return n, mapErr(err)
}

// --- Tokens de sesión y de restablecimiento ---------------------------------

type tokenRepo struct{ *base }

var _ out.TokenRepository = (*tokenRepo)(nil)

func (r *tokenRepo) CreateSession(ctx context.Context, t identity.AuthToken) error {
	if !t.Role.Valid() {
		return domain.NewValidation("role", "is invalid")
	}
	return r.inTx(ctx, func(ctx context.Context, c *gen.Client) error {
		tok, err := c.AuthTokens.Create().
			SetID(newID(t.ID)).
			SetUserID(toUUID(t.UserID)).
			SetToken(t.TokenHash).
			SetExpiresAt(t.ExpiresAt).
			Save(ctx)
		if err != nil {
			return mapErr(err)
		}
		return mapErr(c.AuthRoles.Create().SetTokenID(tok.ID).SetRole(authroles.Role(t.Role)).Exec(ctx))
	})
}

func (r *tokenRepo) FindSessionByHash(ctx context.Context, hash []byte) (identity.AuthToken, error) {
	t, err := r.c(ctx).AuthTokens.Query().Where(authtokens.Token(hash)).WithRoles().Only(ctx)
	if err != nil {
		return identity.AuthToken{}, mapErr(err)
	}
	if t.Edges.Roles == nil {
		// Un token sin rol no concede nada.
		return identity.AuthToken{}, domain.ErrNotFound
	}
	return identity.AuthToken{
		ID:        fromUUID(t.ID),
		UserID:    fromUUID(t.UserID),
		TokenHash: t.Token,
		Role:      vo.AuthRole(t.Edges.Roles.Role),
		ExpiresAt: t.ExpiresAt,
	}, nil
}

func (r *tokenRepo) DeleteSession(ctx context.Context, hash []byte) error {
	_, err := r.c(ctx).AuthTokens.Delete().Where(authtokens.Token(hash)).Exec(ctx)
	return mapErr(err)
}

func (r *tokenRepo) DeleteSessionByID(ctx context.Context, userID, id vo.ID) error {
	return affected(r.c(ctx).AuthTokens.Delete().
		Where(authtokens.ID(toUUID(id)), authtokens.UserID(toUUID(userID))).Exec(ctx))
}

func (r *tokenRepo) DeleteAllSessions(ctx context.Context, userID vo.ID) error {
	_, err := r.c(ctx).AuthTokens.Delete().Where(authtokens.UserID(toUUID(userID))).Exec(ctx)
	return mapErr(err)
}

func (r *tokenRepo) DeleteSessionsExcept(ctx context.Context, userID vo.ID, keep []vo.ID) error {
	q := r.c(ctx).AuthTokens.Delete().Where(authtokens.UserID(toUUID(userID)))
	if len(keep) > 0 {
		q = q.Where(authtokens.IDNotIn(toUUIDs(keep)...))
	}
	_, err := q.Exec(ctx)
	return mapErr(err)
}

func (r *tokenRepo) PurgeExpiredSessions(ctx context.Context, now time.Time) (int, error) {
	n, err := r.c(ctx).AuthTokens.Delete().Where(authtokens.ExpiresAtLT(now.UTC())).Exec(ctx)
	return n, mapErr(err)
}

func (r *tokenRepo) CreateReset(ctx context.Context, t identity.PasswordResetToken) error {
	return mapErr(r.c(ctx).PasswordResetTokens.Create().
		SetID(newID(t.ID)).
		SetUserID(toUUID(t.UserID)).
		SetToken(t.TokenHash).
		SetExpiresAt(t.ExpiresAt).
		SetNillableUsedAt(t.UsedAt).
		Exec(ctx))
}

func (r *tokenRepo) FindResetByHash(ctx context.Context, hash []byte) (identity.PasswordResetToken, error) {
	t, err := r.c(ctx).PasswordResetTokens.Query().Where(passwordresettokens.Token(hash)).Only(ctx)
	if err != nil {
		return identity.PasswordResetToken{}, mapErr(err)
	}
	return identity.PasswordResetToken{
		ID: fromUUID(t.ID), UserID: fromUUID(t.UserID), TokenHash: t.Token,
		ExpiresAt: t.ExpiresAt, UsedAt: t.UsedAt,
	}, nil
}

func (r *tokenRepo) MarkResetUsed(ctx context.Context, id vo.ID, at time.Time) error {
	// Solo marca si sigue sin usar: dos peticiones concurrentes no pueden
	// consumir el mismo token.
	n, err := r.c(ctx).PasswordResetTokens.Update().
		Where(passwordresettokens.ID(toUUID(id)), passwordresettokens.UsedAtIsNil()).
		SetUsedAt(at).Save(ctx)
	return affected(n, err)
}

func (r *tokenRepo) PurgeExpiredResets(ctx context.Context, now time.Time) (int, error) {
	n, err := r.c(ctx).PasswordResetTokens.Delete().
		Where(passwordresettokens.Or(passwordresettokens.ExpiresAtLT(now.UTC()), passwordresettokens.UsedAtNotNil())).
		Exec(ctx)
	return n, mapErr(err)
}

// --- API keys ----------------------------------------------------------------

type apiKeyRepo struct{ *base }

var _ out.APIKeyRepository = (*apiKeyRepo)(nil)

func toAPIKey(k *gen.APIKey) identity.APIKey {
	return identity.APIKey{
		ID: fromUUID(k.ID), UserID: fromUUID(k.UserID), Name: k.Name, TokenHash: k.Token,
		ExpiresAt: k.ExpiresAt, LastUsedAt: k.LastUsedAt, CreatedAt: k.CreatedAt,
	}
}

func (r *apiKeyRepo) Create(ctx context.Context, k identity.APIKey) error {
	return mapErr(r.c(ctx).APIKey.Create().
		SetID(newID(k.ID)).
		SetUserID(toUUID(k.UserID)).
		SetName(k.Name).
		SetToken(k.TokenHash).
		SetNillableExpiresAt(k.ExpiresAt).
		Exec(ctx))
}

func (r *apiKeyRepo) FindByHash(ctx context.Context, hash []byte) (identity.APIKey, error) {
	k, err := r.c(ctx).APIKey.Query().Where(apikey.Token(hash)).Only(ctx)
	if err != nil {
		return identity.APIKey{}, mapErr(err)
	}
	return toAPIKey(k), nil
}

func (r *apiKeyRepo) ListByUser(ctx context.Context, userID vo.ID) ([]identity.APIKey, error) {
	ks, err := r.c(ctx).APIKey.Query().Where(apikey.UserID(toUUID(userID))).
		Order(gen.Desc(apikey.FieldCreatedAt)).All(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]identity.APIKey, len(ks))
	for i, k := range ks {
		out[i] = toAPIKey(k)
	}
	return out, nil
}

func (r *apiKeyRepo) Delete(ctx context.Context, userID, id vo.ID) error {
	return affected(r.c(ctx).APIKey.Delete().
		Where(apikey.ID(toUUID(id)), apikey.UserID(toUUID(userID))).Exec(ctx))
}

func (r *apiKeyRepo) TouchLastUsed(ctx context.Context, id vo.ID, at time.Time) error {
	return mapErr(r.c(ctx).APIKey.UpdateOneID(toUUID(id)).SetLastUsedAt(at).Exec(ctx))
}

// aiCredentialRepo guarda el blob cifrado de claves de IA en users
// (ADR-021). Las claves son del usuario, no de la colección, así que no
// lleva TenantID: igual que el resto de repositorios de identidad.
type aiCredentialRepo struct{ *base }

func (r *aiCredentialRepo) GetAICredentials(ctx context.Context, userID vo.ID) ([]byte, error) {
	u, err := r.c(ctx).User.Query().Where(user.ID(toUUID(userID))).Select(user.FieldAiCredentials).Only(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	if u.AiCredentials == nil {
		return nil, nil
	}
	return *u.AiCredentials, nil
}

func (r *aiCredentialRepo) SetAICredentials(ctx context.Context, userID vo.ID, sealed []byte) error {
	upd := r.c(ctx).User.UpdateOneID(toUUID(userID))
	if len(sealed) == 0 {
		upd.ClearAiCredentials()
	} else {
		upd.SetAiCredentials(sealed)
	}
	return mapErr(upd.Exec(ctx))
}
