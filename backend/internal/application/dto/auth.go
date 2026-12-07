package dto

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// RegisterCmd registra una cuenta local (POST /users/register).
type RegisterCmd struct {
	InvitationToken string
	Name            string
	Email           string
	Password        string
}

// Validate aplica la política de contraseñas NIST SP 800-63B.
func (c RegisterCmd) Validate() error {
	var v domain.Validator
	v.Check(strings.TrimSpace(c.Name) != "", "name", "is required")
	v.Check(utf8.RuneCountInString(c.Name) <= identity.MaxUserNameLength, "name", "is too long")
	_, err := vo.ParseEmail(c.Email)
	v.Merge("", err)
	v.Merge("", identity.ValidatePassword(c.Password, c.Email, c.Name))
	return v.Err()
}

// LoginCmd inicia sesión local (POST /users/login).
type LoginCmd struct {
	Username     string
	Password     string
	StayLoggedIn bool
	ClientIP     string
	UserAgent    string
}

// Validate comprueba la forma, sin revelar nada sobre la cuenta.
func (c LoginCmd) Validate() error {
	var v domain.Validator
	v.Check(strings.TrimSpace(c.Username) != "", "username", "is required")
	v.Check(c.Password != "", "password", "is required")
	v.Merge("", identity.ValidatePasswordLength(c.Password))
	return v.Err()
}

// SessionTokens es el resultado de un login o refresh: los tokens en claro se
// devuelven una única vez y nunca se guardan.
type SessionTokens struct {
	Token           string
	AttachmentToken string
	ExpiresAt       time.Time
}

// ForgotPasswordCmd solicita un enlace de restablecimiento.
type ForgotPasswordCmd struct {
	Email string
}

// ResetPasswordCmd fija una contraseña con un token de restablecimiento.
type ResetPasswordCmd struct {
	Token    string
	Password string
}

// Validate comprueba token y contraseña nueva.
func (c ResetPasswordCmd) Validate() error {
	var v domain.Validator
	v.Check(len(c.Token) >= identity.MinResetTokenLength, "token", "is invalid")
	v.Merge("", identity.ValidatePassword(c.Password, "", ""))
	return v.Err()
}

// ChangePasswordCmd cambia la contraseña del usuario autenticado.
type ChangePasswordCmd struct {
	Current string
	New     string
}

// Validate comprueba la contraseña nueva.
func (c ChangePasswordCmd) Validate() error {
	var v domain.Validator
	v.Check(c.Current != "", "current", "is required")
	v.Merge("", identity.ValidatePassword(c.New, "", ""))
	v.Check(c.Current != c.New, "new", "must differ from the current password")
	return v.Err()
}

// OIDCStart son los valores que el adaptador guarda en cookies HttpOnly
// antes de redirigir al proveedor.
type OIDCStart struct {
	RedirectURL  string
	State        string
	Nonce        string
	PKCEVerifier string
}

// OIDCCallbackCmd completa el login OIDC.
type OIDCCallbackCmd struct {
	Code          string
	State         string
	ExpectedState string
	Nonce         string
	PKCEVerifier  string
}

// Validate comprueba que state coincide y que hay código y verificador.
func (c OIDCCallbackCmd) Validate() error {
	if c.Code == "" || c.State == "" || c.PKCEVerifier == "" || c.Nonce == "" {
		return domain.ErrUnauthorized
	}
	if c.State != c.ExpectedState {
		return domain.ErrUnauthorized
	}
	return nil
}

// CreateAPIKeyCmd crea una API key.
type CreateAPIKeyCmd struct {
	Name      string
	ExpiresAt *time.Time
}

// Validate comprueba el nombre y la caducidad.
func (c CreateAPIKeyCmd) Validate(now time.Time) error {
	var v domain.Validator
	v.Check(strings.TrimSpace(c.Name) != "", "name", "is required")
	v.Check(utf8.RuneCountInString(c.Name) <= identity.MaxAPIKeyNameLength, "name", "is too long")
	if c.ExpiresAt != nil {
		v.Check(c.ExpiresAt.After(now), "expiresAt", "must be in the future")
	}
	return v.Err()
}

// APIKeyOut describe una API key sin el secreto.
type APIKeyOut struct {
	ID         vo.ID
	Name       string
	ExpiresAt  *time.Time
	LastUsedAt *time.Time
	CreatedAt  time.Time
}

// APIKeyCreated incluye el token "bh_..." en claro, mostrado una única vez.
type APIKeyCreated struct {
	APIKeyOut
	Token string
}

// UserOut es el perfil público del usuario autenticado.
type UserOut struct {
	ID             vo.ID
	Name           string
	Email          string
	IsSuperuser    bool
	IsOIDC         bool
	DefaultGroupID *vo.ID
	GroupIDs       []vo.ID
	CreatedAt      time.Time
}

// UpdateUserCmd actualiza el perfil.
type UpdateUserCmd struct {
	Name           string
	Email          string
	DefaultGroupID *vo.ID
}

// Validate comprueba el perfil.
func (c UpdateUserCmd) Validate() error {
	var v domain.Validator
	v.Check(strings.TrimSpace(c.Name) != "", "name", "is required")
	v.Check(utf8.RuneCountInString(c.Name) <= identity.MaxUserNameLength, "name", "is too long")
	_, err := vo.ParseEmail(c.Email)
	v.Merge("", err)
	return v.Err()
}
