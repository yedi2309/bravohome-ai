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
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// IdentityDeps agrupa los puertos que usan AuthUseCase, SessionResolver y
// UserUseCase. Events, Mailer y OIDC pueden ser nil.
type IdentityDeps struct {
	UoW         out.UnitOfWork
	Users       out.UserRepository
	Tokens      out.TokenRepository
	APIKeys     out.APIKeyRepository
	Groups      out.GroupRepository
	Invitations out.InvitationRepository
	Bootstrap   in.GroupBootstrapper

	Hasher  out.PasswordHasher
	Secrets out.TokenService
	OIDC    out.OIDCProvider
	Mailer  out.Mailer
	Audit   out.SecurityAuditLogger
	Events  out.EventPublisher
	Clock   out.Clock
}

// IdentityOptions reflejan BRAVOHOME_OPTIONS_* y BRAVOHOME_DEMO.
type IdentityOptions struct {
	AllowRegistration bool
	AllowLocalLogin   bool
	Demo              bool
	// BaseURL es la URL pública (BRAVOHOME_OPTIONS_HOSTNAME) para los enlaces
	// de correo; vacía deja los enlaces relativos.
	BaseURL          string
	DefaultCurrency  vo.CurrencyCode
	DefaultGroupName string
}

func (d *IdentityDeps) now() time.Time {
	if d.Clock == nil {
		return time.Now().UTC()
	}
	return d.Clock.Now()
}

func (d *IdentityDeps) audit(ctx context.Context, ev out.AuditEvent, outcome out.Outcome, actor *vo.ID, tenant *vo.TenantID, detail map[string]string) {
	if d.Audit == nil {
		return
	}
	d.Audit.Record(ctx, out.AuditRecord{Event: ev, Actor: actor, Tenant: tenant, Outcome: outcome, Detail: detail, At: d.now()})
}

func (d *IdentityDeps) check() error {
	if d.UoW == nil || d.Users == nil || d.Tokens == nil || d.APIKeys == nil || d.Groups == nil ||
		d.Invitations == nil || d.Hasher == nil || d.Secrets == nil || d.Bootstrap == nil {
		return errors.New("usecases: incomplete identity dependencies")
	}
	return nil
}

// issueSession crea el par de tokens de sesión (rol user + rol attachments)
// con el mismo TTL. Solo se guardan sus SHA-256.
func (d *IdentityDeps) issueSession(ctx context.Context, userID vo.ID, ttl time.Duration) (dto.SessionTokens, error) {
	exp := d.now().Add(ttl)
	userTok, userHash, err := d.Secrets.NewSessionToken()
	if err != nil {
		return dto.SessionTokens{}, err
	}
	attTok, attHash, err := d.Secrets.NewSessionToken()
	if err != nil {
		return dto.SessionTokens{}, err
	}
	err = d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		if err := d.Tokens.CreateSession(ctx, identity.AuthToken{
			ID: vo.NewID(), UserID: userID, TokenHash: userHash, Role: vo.AuthRoleUser, ExpiresAt: exp,
		}); err != nil {
			return err
		}
		return d.Tokens.CreateSession(ctx, identity.AuthToken{
			ID: vo.NewID(), UserID: userID, TokenHash: attHash, Role: vo.AuthRoleAttachments, ExpiresAt: exp,
		})
	})
	if err != nil {
		return dto.SessionTokens{}, fmt.Errorf("issue session: %w", err)
	}
	return dto.SessionTokens{Token: userTok, AttachmentToken: attTok, ExpiresAt: exp}, nil
}

// createPersonalGroup crea la colección personal de un usuario nuevo, lo
// hace propietario, la marca como colección por defecto y la inicializa.
// Debe llamarse dentro de una transacción.
func (d *IdentityDeps) createPersonalGroup(ctx context.Context, u *identity.User, opts IdentityOptions) error {
	currency := opts.DefaultCurrency
	if currency == "" {
		currency = vo.DefaultCurrency
	}
	name := strings.TrimSpace(opts.DefaultGroupName)
	if name == "" {
		name = "Home"
	}
	g := identity.Group{ID: vo.NewID(), Name: name, Currency: currency}
	if err := g.Validate(); err != nil {
		return err
	}
	created, err := d.Groups.Create(ctx, g, u.ID)
	if err != nil {
		return fmt.Errorf("create group: %w", err)
	}
	if err := d.Bootstrap.Bootstrap(ctx, created.Tenant()); err != nil {
		return err
	}
	gid := created.ID
	u.DefaultGroupID = &gid
	updated, err := d.Users.Update(ctx, *u)
	if err != nil {
		return err
	}
	*u = updated
	return nil
}

// isNotFound simplifica la comprobación de ErrNotFound.
func isNotFound(err error) bool { return errors.Is(err, domain.ErrNotFound) }

// unauthorized devuelve ErrUnauthorized sin detalles para el cliente.
func unauthorized() error { return domain.ErrUnauthorized }
