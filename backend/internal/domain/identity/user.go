// Package identity modela usuarios, colecciones (groups), pertenencias,
// invitaciones y credenciales (tokens de sesión, API keys y tokens de reset).
package identity

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// MaxSettingsBytes limita el JSON de preferencias sincronizadas (64 KiB).
const MaxSettingsBytes = 64 << 10

// MaxUserNameLength limita el nombre visible.
const MaxUserNameLength = 255

// User es una persona con cuenta. PasswordHash está vacío en cuentas solo OIDC.
type User struct {
	ID             vo.ID
	Name           string
	Email          vo.Email
	PasswordHash   string
	IsSuperuser    bool
	ActivatedOn    *time.Time
	OIDCIssuer     string
	OIDCSubject    string
	DefaultGroupID *vo.ID
	Settings       []byte
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Validate comprueba las invariantes del usuario.
func (u *User) Validate() error {
	var v domain.Validator
	v.Check(strings.TrimSpace(u.Name) != "", "name", "is required")
	v.Check(utf8.RuneCountInString(u.Name) <= MaxUserNameLength, "name", "is too long")
	v.Check(!u.Email.IsZero(), "email", "is required")
	v.Check(len(u.Settings) <= MaxSettingsBytes, "settings", "exceeds 64 KiB")
	v.Check((u.OIDCIssuer == "") == (u.OIDCSubject == ""), "oidc", "issuer and subject must be set together")
	v.Check(u.PasswordHash != "" || u.IsOIDC(), "password", "is required for local accounts")
	return v.Err()
}

// IsOIDC indica si la cuenta está vinculada a un proveedor OIDC.
func (u *User) IsOIDC() bool { return u.OIDCIssuer != "" && u.OIDCSubject != "" }

// HasLocalPassword indica si la cuenta puede iniciar sesión con contraseña.
func (u *User) HasLocalPassword() bool { return u.PasswordHash != "" }

// SetSettings sustituye las preferencias comprobando el límite de tamaño.
func (u *User) SetSettings(raw []byte) error {
	if len(raw) > MaxSettingsBytes {
		return domain.NewValidation("settings", "exceeds 64 KiB")
	}
	u.Settings = append([]byte(nil), raw...)
	return nil
}
