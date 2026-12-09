package usecases

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// ErrOIDCUnavailable indica que OIDC no está activo o el IdP no responde.
var ErrOIDCUnavailable = errors.New("oidc is not available")

// mailTimeout acota el envío asíncrono del correo de recuperación.
const mailTimeout = 30 * time.Second

// AuthUseCase implementa in.AuthUseCase (UC1–UC3).
type AuthUseCase struct {
	d    *IdentityDeps
	opts IdentityOptions
	// dispatch ejecuta trabajo en segundo plano (envío de correo). En tests
	// se sustituye por una ejecución síncrona.
	dispatch func(func())
}

var _ in.AuthUseCase = (*AuthUseCase)(nil)

// NewAuthUseCase crea el caso de uso.
func NewAuthUseCase(d *IdentityDeps, opts IdentityOptions) (*AuthUseCase, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	return &AuthUseCase{d: d, opts: opts, dispatch: func(f func()) { go f() }}, nil
}

// WithDispatcher sustituye el ejecutor de tareas en segundo plano.
func (a *AuthUseCase) WithDispatcher(f func(func())) *AuthUseCase { a.dispatch = f; return a }

// Register crea una cuenta local. Sin invitación crea además la colección
// personal con sus datos iniciales; con invitación la une a esa colección
// con rol user. Todo ocurre en una transacción.
func (a *AuthUseCase) Register(ctx context.Context, cmd dto.RegisterCmd) error {
	if !a.opts.AllowRegistration && cmd.InvitationToken == "" {
		return domain.ErrForbidden
	}
	if err := cmd.Validate(); err != nil {
		return err
	}
	email, _ := vo.ParseEmail(cmd.Email)
	// Argon2id fuera de la transacción: no retiene el bloqueo de escritura.
	hash, err := a.d.Hasher.Hash(cmd.Password)
	if err != nil {
		return err
	}
	now := a.d.now()
	return a.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := a.d.Users.FindByEmail(ctx, email); err == nil {
			// Mismo mensaje genérico para cualquier conflicto (HU-01).
			return domain.ErrConflict
		} else if !isNotFound(err) {
			return err
		}
		count, err := a.d.Users.Count(ctx)
		if err != nil {
			return err
		}
		u := identity.User{
			ID: vo.NewID(), Name: strings.TrimSpace(cmd.Name), Email: email, PasswordHash: hash,
			IsSuperuser: count == 0, ActivatedOn: &now,
		}
		if err := u.Validate(); err != nil {
			return err
		}
		if cmd.InvitationToken == "" {
			created, err := a.d.Users.Create(ctx, u)
			if err != nil {
				return err
			}
			return a.d.createPersonalGroup(ctx, &created, a.opts)
		}
		inv, err := a.d.Invitations.FindByHash(ctx, a.d.Secrets.HashSessionToken(cmd.InvitationToken))
		if err != nil {
			if isNotFound(err) {
				return domain.NewValidation("token", "is invalid or expired")
			}
			return err
		}
		if err := inv.Consume(now); err != nil {
			return domain.NewValidation("token", "is invalid or expired")
		}
		if err := a.d.Invitations.Save(ctx, inv); err != nil {
			return err
		}
		gid := inv.GroupID.ID()
		u.DefaultGroupID = &gid
		created, err := a.d.Users.Create(ctx, u)
		if err != nil {
			return err
		}
		return a.d.Groups.AddMember(ctx, identity.Membership{UserID: created.ID, GroupID: inv.GroupID, Role: vo.RoleUser})
	})
}

// Login verifica credenciales locales. Cualquier fallo (email inexistente,
// cuenta sin contraseña local o contraseña errónea) cuesta lo mismo que una
// verificación Argon2id real y devuelve el mismo ErrUnauthorized.
func (a *AuthUseCase) Login(ctx context.Context, cmd dto.LoginCmd) (dto.SessionTokens, error) {
	if !a.opts.AllowLocalLogin {
		return dto.SessionTokens{}, domain.ErrForbidden
	}
	if err := cmd.Validate(); err != nil {
		return dto.SessionTokens{}, err
	}
	detail := map[string]string{"ip": cmd.ClientIP, "method": "local"}
	fail := func(reason string, actor *vo.ID) (dto.SessionTokens, error) {
		detail["reason"] = reason
		a.d.audit(ctx, out.AuditLoginFailure, out.OutcomeFailure, actor, nil, detail)
		return dto.SessionTokens{}, unauthorized()
	}
	email, err := vo.ParseEmail(cmd.Username)
	if err != nil {
		a.d.Hasher.DummyVerify(cmd.Password)
		return fail("invalid_credentials", nil)
	}
	u, err := a.d.Users.FindByEmail(ctx, email)
	switch {
	case isNotFound(err):
		a.d.Hasher.DummyVerify(cmd.Password)
		return fail("invalid_credentials", nil)
	case err != nil:
		return dto.SessionTokens{}, err
	case !u.HasLocalPassword():
		a.d.Hasher.DummyVerify(cmd.Password)
		return fail("invalid_credentials", &u.ID)
	}
	ok, err := a.d.Hasher.Verify(u.PasswordHash, cmd.Password)
	if err != nil || !ok {
		return fail("invalid_credentials", &u.ID)
	}
	tokens, err := a.d.issueSession(ctx, u.ID, identity.SessionDuration(cmd.StayLoggedIn))
	if err != nil {
		return dto.SessionTokens{}, err
	}
	a.d.audit(ctx, out.AuditLoginSuccess, out.OutcomeSuccess, &u.ID, nil, detail)
	return tokens, nil
}

// StartOIDC genera state, nonce y verificador PKCE y la URL del IdP.
func (a *AuthUseCase) StartOIDC(ctx context.Context) (dto.OIDCStart, error) {
	if a.d.OIDC == nil || !a.d.OIDC.Enabled() {
		return dto.OIDCStart{}, ErrOIDCUnavailable
	}
	var vals [3]string
	for i := range vals {
		s, err := a.d.Secrets.RandomSecret()
		if err != nil {
			return dto.OIDCStart{}, err
		}
		vals[i] = s
	}
	redirect := a.d.OIDC.AuthCodeURL(vals[0], vals[1], vals[2])
	if redirect == "" {
		return dto.OIDCStart{}, ErrOIDCUnavailable
	}
	return dto.OIDCStart{RedirectURL: redirect, State: vals[0], Nonce: vals[1], PKCEVerifier: vals[2]}, nil
}

// CompleteOIDC canjea el código y crea o vincula la cuenta por
// (issuer, subject). Solo se vincula a una cuenta local existente con el
// mismo email si el IdP afirma email_verified (evita apropiación de cuentas).
func (a *AuthUseCase) CompleteOIDC(ctx context.Context, cmd dto.OIDCCallbackCmd) (dto.SessionTokens, error) {
	if a.d.OIDC == nil || !a.d.OIDC.Enabled() {
		return dto.SessionTokens{}, ErrOIDCUnavailable
	}
	if err := cmd.Validate(); err != nil {
		a.d.audit(ctx, out.AuditOIDCCallback, out.OutcomeFailure, nil, nil, map[string]string{"reason": "state_mismatch"})
		return dto.SessionTokens{}, err
	}
	claims, err := a.d.OIDC.Exchange(ctx, cmd.Code, cmd.PKCEVerifier, cmd.Nonce)
	if err != nil {
		a.d.audit(ctx, out.AuditOIDCCallback, out.OutcomeFailure, nil, nil, map[string]string{"reason": "exchange_failed"})
		if errors.Is(err, domain.ErrForbidden) {
			return dto.SessionTokens{}, domain.ErrForbidden
		}
		return dto.SessionTokens{}, unauthorized()
	}
	var userID vo.ID
	err = a.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		u, err := a.d.Users.FindByOIDC(ctx, claims.Issuer, claims.Subject)
		if err == nil {
			userID = u.ID
			return nil
		}
		if !isNotFound(err) {
			return err
		}
		email, err := vo.ParseEmail(claims.Email)
		if err != nil {
			return unauthorized()
		}
		existing, err := a.d.Users.FindByEmail(ctx, email)
		switch {
		case err == nil:
			if !claims.EmailVerified || existing.IsOIDC() {
				return domain.ErrConflict
			}
			existing.OIDCIssuer, existing.OIDCSubject = claims.Issuer, claims.Subject
			if _, err := a.d.Users.Update(ctx, existing); err != nil {
				return err
			}
			userID = existing.ID
			return nil
		case !isNotFound(err):
			return err
		}
		now := a.d.now()
		name := claims.Name
		if strings.TrimSpace(name) == "" {
			name = email.LocalPart()
		}
		count, err := a.d.Users.Count(ctx)
		if err != nil {
			return err
		}
		nu := identity.User{
			ID: vo.NewID(), Name: truncateRunes(name, identity.MaxUserNameLength), Email: email,
			IsSuperuser: count == 0, ActivatedOn: &now, OIDCIssuer: claims.Issuer, OIDCSubject: claims.Subject,
		}
		if err := nu.Validate(); err != nil {
			return err
		}
		created, err := a.d.Users.Create(ctx, nu)
		if err != nil {
			return err
		}
		userID = created.ID
		return a.d.createPersonalGroup(ctx, &created, a.opts)
	})
	if err != nil {
		a.d.audit(ctx, out.AuditOIDCCallback, out.OutcomeFailure, nil, nil, map[string]string{"reason": "account_resolution"})
		return dto.SessionTokens{}, err
	}
	tokens, err := a.d.issueSession(ctx, userID, identity.OIDCSessionTTL)
	if err != nil {
		return dto.SessionTokens{}, err
	}
	a.d.audit(ctx, out.AuditOIDCCallback, out.OutcomeSuccess, &userID, nil, nil)
	a.d.audit(ctx, out.AuditLoginSuccess, out.OutcomeSuccess, &userID, nil, map[string]string{"method": "oidc"})
	return tokens, nil
}

// Logout revoca la sesión actual. Una API key no es una sesión: se revoca
// desde /users/self/api-keys.
func (a *AuthUseCase) Logout(ctx context.Context, actor dto.Actor) error {
	if actor.ViaAPIKey {
		return domain.NewValidation("token", "api keys cannot log out; revoke the key instead")
	}
	if actor.UserID.IsZero() || actor.TokenID.IsZero() {
		return unauthorized()
	}
	if err := a.d.Tokens.DeleteSessionByID(ctx, actor.UserID, actor.TokenID); err != nil && !isNotFound(err) {
		return err
	}
	return nil
}

// LogoutAll revoca todas las sesiones del usuario; conserva las API keys.
func (a *AuthUseCase) LogoutAll(ctx context.Context, actor dto.Actor) error {
	if actor.UserID.IsZero() {
		return unauthorized()
	}
	return a.d.Tokens.DeleteAllSessions(ctx, actor.UserID)
}

// Refresh rota la sesión: emite un par nuevo y revoca el token usado. Si la
// sesión era de "mantener sesión" el nuevo par conserva el TTL largo.
func (a *AuthUseCase) Refresh(ctx context.Context, actor dto.Actor) (dto.SessionTokens, error) {
	if actor.ViaAPIKey {
		return dto.SessionTokens{}, domain.NewValidation("token", "api keys cannot be refreshed")
	}
	if err := actor.RequireUserToken(); err != nil {
		return dto.SessionTokens{}, err
	}
	remember := actor.SessionExpiresAt.Sub(a.d.now()) > identity.SessionTTL
	var tokens dto.SessionTokens
	err := a.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		if err := a.d.Tokens.DeleteSessionByID(ctx, actor.UserID, actor.TokenID); err != nil {
			if isNotFound(err) {
				return unauthorized()
			}
			return err
		}
		t, err := a.d.issueSession(ctx, actor.UserID, identity.SessionDuration(remember))
		tokens = t
		return err
	})
	return tokens, err
}

// ForgotPassword responde siempre igual (sin enumeración). Si la cuenta
// existe y tiene contraseña local crea un token de 1 h y envía el enlace en
// segundo plano, para que el tiempo de respuesta no dependa del SMTP.
func (a *AuthUseCase) ForgotPassword(ctx context.Context, cmd dto.ForgotPasswordCmd) error {
	if a.opts.Demo {
		return domain.ErrForbidden
	}
	email, err := vo.ParseEmail(cmd.Email)
	if err != nil {
		return nil
	}
	// La respuesta es siempre la misma (sin enumeración); los fallos internos
	// quedan en la auditoría para que el operador los vea.
	link, err := a.issueReset(ctx, email)
	if err != nil {
		a.d.audit(ctx, out.AuditPasswordReset, out.OutcomeFailure, nil, nil, map[string]string{"reason": "issue_failed"})
		return nil
	}
	if link == "" {
		return nil
	}
	if a.d.Mailer == nil || !a.d.Mailer.Enabled() {
		return nil
	}
	mailer := a.d.Mailer
	bg := context.WithoutCancel(ctx)
	a.dispatch(func() {
		ctx, cancel := context.WithTimeout(bg, mailTimeout)
		defer cancel()
		err := mailer.Send(ctx, out.Mail{
			To:      email,
			Subject: "BravoHome: restablecer contraseña / reset your password",
			Text: "Usa este enlace en la próxima hora para elegir una contraseña nueva.\n" +
				"Use this link within one hour to choose a new password.\n\n" + link +
				"\n\nSi no lo has pedido, ignora este mensaje. / If you did not ask for it, ignore this message.\n",
		})
		if err != nil {
			a.d.audit(ctx, out.AuditPasswordReset, out.OutcomeFailure, nil, nil, map[string]string{"reason": "mail_failed"})
		}
	})
	return nil
}

// issueReset crea un token de restablecimiento y devuelve el enlace. Devuelve
// "" sin error si la cuenta no existe o no tiene contraseña local.
func (a *AuthUseCase) issueReset(ctx context.Context, email vo.Email) (string, error) {
	u, err := a.d.Users.FindByEmail(ctx, email)
	if err != nil {
		if isNotFound(err) {
			return "", nil
		}
		return "", err
	}
	if !u.HasLocalPassword() {
		return "", nil
	}
	plain, hash, err := a.d.Secrets.NewSessionToken()
	if err != nil {
		return "", err
	}
	if err := a.d.Tokens.CreateReset(ctx, identity.PasswordResetToken{
		ID: vo.NewID(), UserID: u.ID, TokenHash: hash, ExpiresAt: a.d.now().Add(identity.PasswordResetTTL),
	}); err != nil {
		return "", err
	}
	return strings.TrimRight(a.opts.BaseURL, "/") + "/reset-password?token=" + url.QueryEscape(plain), nil
}

// ResetPassword fija la contraseña nueva de forma atómica: consume el token
// (una sola vez), actualiza el hash y revoca todas las sesiones.
func (a *AuthUseCase) ResetPassword(ctx context.Context, cmd dto.ResetPasswordCmd) error {
	if err := cmd.Validate(); err != nil {
		return err
	}
	hash, err := a.d.Hasher.Hash(cmd.Password)
	if err != nil {
		return err
	}
	invalid := domain.NewValidation("token", "is invalid or expired")
	var userID vo.ID
	err = a.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		t, err := a.d.Tokens.FindResetByHash(ctx, a.d.Secrets.HashSessionToken(cmd.Token))
		if err != nil {
			if isNotFound(err) {
				return invalid
			}
			return err
		}
		now := a.d.now()
		if err := t.MarkUsed(now); err != nil {
			return invalid
		}
		if err := a.d.Tokens.MarkResetUsed(ctx, t.ID, now); err != nil {
			if isNotFound(err) {
				return invalid
			}
			return err
		}
		u, err := a.d.Users.FindByID(ctx, t.UserID)
		if err != nil {
			return err
		}
		if err := identity.ValidatePassword(cmd.Password, u.Email.String(), u.Name); err != nil {
			return err
		}
		if err := a.d.Users.UpdatePassword(ctx, u.ID, hash); err != nil {
			return err
		}
		userID = u.ID
		return a.d.Tokens.DeleteAllSessions(ctx, u.ID)
	})
	if err != nil {
		a.d.audit(ctx, out.AuditPasswordReset, out.OutcomeFailure, nil, nil, map[string]string{"reason": "invalid_token_or_password"})
		return err
	}
	a.d.audit(ctx, out.AuditPasswordReset, out.OutcomeSuccess, &userID, nil, map[string]string{"method": "reset_token"})
	return nil
}

// IssueResetLink lo usa la CLI offline "reset-password".
func (a *AuthUseCase) IssueResetLink(ctx context.Context, email string) (string, error) {
	e, err := vo.ParseEmail(email)
	if err != nil {
		return "", err
	}
	link, err := a.issueReset(ctx, e)
	if err != nil {
		return "", err
	}
	if link == "" {
		return "", fmt.Errorf("user %w", domain.ErrNotFound)
	}
	return link, nil
}

func truncateRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// DemoAccount crea, si no existe, la cuenta del modo demo con su colección
// personal y devuelve el actor propietario de esa colección. created indica
// si se acaba de crear (la contraseña la fija el operador con
// BRAVOHOME_DEMO_PASSWORD y no pasa por la política de registro).
func (a *AuthUseCase) DemoAccount(ctx context.Context, email, password string) (actor dto.Actor, created bool, err error) {
	addr, err := vo.ParseEmail(email)
	if err != nil {
		return dto.Actor{}, false, err
	}
	if len(password) < identity.MinDemoPasswordLength {
		return dto.Actor{}, false, domain.NewValidation("demoPassword", "is too short")
	}
	u, err := a.d.Users.FindByEmail(ctx, addr)
	if err == nil {
		if u.DefaultGroupID == nil {
			return dto.Actor{}, false, domain.ErrConflict
		}
		tenant, err := vo.NewTenantID(*u.DefaultGroupID)
		if err != nil {
			return dto.Actor{}, false, err
		}
		return dto.Actor{UserID: u.ID, Tenant: tenant, Role: vo.RoleOwner, TokenRole: vo.AuthRoleUser}, false, nil
	}
	if !isNotFound(err) {
		return dto.Actor{}, false, err
	}
	hash, err := a.d.Hasher.Hash(password)
	if err != nil {
		return dto.Actor{}, false, err
	}
	now := a.d.now()
	err = a.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		nu := identity.User{ID: vo.NewID(), Name: "Demo", Email: addr, PasswordHash: hash, ActivatedOn: &now}
		if err := nu.Validate(); err != nil {
			return err
		}
		if u, err = a.d.Users.Create(ctx, nu); err != nil {
			return err
		}
		return a.d.createPersonalGroup(ctx, &u, a.opts)
	})
	if err != nil {
		return dto.Actor{}, false, err
	}
	tenant, err := vo.NewTenantID(*u.DefaultGroupID)
	if err != nil {
		return dto.Actor{}, false, err
	}
	return dto.Actor{UserID: u.ID, Tenant: tenant, Role: vo.RoleOwner, TokenRole: vo.AuthRoleUser}, true, nil
}
