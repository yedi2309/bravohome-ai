package usecases

import (
	"context"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// apiKeyTouchInterval evita escribir last_used_at en cada petición.
const apiKeyTouchInterval = time.Minute

// SessionResolver implementa in.SessionResolver para el middleware
// (mwAuthToken + mwTenant).
type SessionResolver struct {
	d *IdentityDeps
}

var _ in.SessionResolver = (*SessionResolver)(nil)

// NewSessionResolver crea el resolvedor.
func NewSessionResolver(d *IdentityDeps) (*SessionResolver, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	return &SessionResolver{d: d}, nil
}

// ResolveSession valida un token opaco de sesión. Un valor con prefijo de API
// key nunca se acepta como sesión.
func (s *SessionResolver) ResolveSession(ctx context.Context, token string) (in.Principal, error) {
	if token == "" || identity.LooksLikeAPIKey(token) || len(token) > 512 {
		return in.Principal{}, unauthorized()
	}
	t, err := s.d.Tokens.FindSessionByHash(ctx, s.d.Secrets.HashSessionToken(token))
	if err != nil {
		if isNotFound(err) {
			return in.Principal{}, unauthorized()
		}
		return in.Principal{}, err
	}
	if !t.Valid(s.d.now()) {
		return in.Principal{}, unauthorized()
	}
	return in.Principal{UserID: t.UserID, TokenID: t.ID, TokenRole: t.Role, ExpiresAt: t.ExpiresAt}, nil
}

// ResolveAPIKey valida una API key "bh_..." por su HMAC.
func (s *SessionResolver) ResolveAPIKey(ctx context.Context, key string) (in.Principal, error) {
	if !identity.LooksLikeAPIKey(key) || len(key) > 512 {
		return in.Principal{}, unauthorized()
	}
	k, err := s.d.APIKeys.FindByHash(ctx, s.d.Secrets.HashAPIKey(key))
	if err != nil {
		if isNotFound(err) {
			return in.Principal{}, unauthorized()
		}
		return in.Principal{}, err
	}
	now := s.d.now()
	if !k.Valid(now) {
		return in.Principal{}, unauthorized()
	}
	if k.LastUsedAt == nil || now.Sub(*k.LastUsedAt) > apiKeyTouchInterval {
		_ = s.d.APIKeys.TouchLastUsed(ctx, k.ID, now)
	}
	p := in.Principal{UserID: k.UserID, TokenID: k.ID, TokenRole: vo.AuthRoleUser, ViaAPIKey: true}
	if k.ExpiresAt != nil {
		p.ExpiresAt = *k.ExpiresAt
	}
	return p, nil
}

// ResolveTenant elige la colección: la pedida (X-Tenant o ?tenant), la
// colección por defecto del usuario o, en su defecto, la primera. Comprueba
// la pertenencia y registra "tenant.access.denied" si falla (OWASP API1).
func (s *SessionResolver) ResolveTenant(ctx context.Context, p in.Principal, requested *vo.ID) (dto.Actor, error) {
	u, err := s.d.Users.FindByID(ctx, p.UserID)
	if err != nil {
		if isNotFound(err) {
			return dto.Actor{}, unauthorized()
		}
		return dto.Actor{}, err
	}
	explicit := requested != nil && !requested.IsZero()
	var gid vo.ID
	switch {
	case explicit:
		gid = *requested
	case u.DefaultGroupID != nil:
		gid = *u.DefaultGroupID
	}
	var m identity.Membership
	if !gid.IsZero() {
		m, err = s.membership(ctx, gid, u.ID)
		if err != nil && (explicit || !isNotFound(err)) {
			if isNotFound(err) {
				uid := u.ID
				tenant, _ := vo.NewTenantID(gid)
				s.d.audit(ctx, out.AuditTenantDenied, out.OutcomeDenied, &uid, &tenant, map[string]string{"reason": "not_a_member"})
				return dto.Actor{}, domain.ErrForbidden
			}
			return dto.Actor{}, err
		}
	}
	if gid.IsZero() || err != nil {
		// Sin colección por defecto (o ya no es miembro): la primera.
		groups, err := s.d.Groups.ListForUser(ctx, u.ID)
		if err != nil {
			return dto.Actor{}, err
		}
		if len(groups) == 0 {
			return dto.Actor{}, domain.ErrForbidden
		}
		if m, err = s.membership(ctx, groups[0].ID, u.ID); err != nil {
			return dto.Actor{}, err
		}
	}
	tenant := m.GroupID
	return dto.Actor{
		UserID: u.ID, Tenant: tenant, Role: m.Role, TokenRole: p.TokenRole, TokenID: p.TokenID,
		ViaAPIKey: p.ViaAPIKey, SessionExpiresAt: p.ExpiresAt,
	}, nil
}

func (s *SessionResolver) membership(ctx context.Context, gid, userID vo.ID) (identity.Membership, error) {
	tenant, err := vo.NewTenantID(gid)
	if err != nil {
		return identity.Membership{}, domain.ErrNotFound
	}
	return s.d.Groups.Membership(ctx, tenant, userID)
}
