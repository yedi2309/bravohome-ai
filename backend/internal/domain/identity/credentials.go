package identity

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Duraciones de las credenciales (ADR-005).
const (
	SessionTTL           = 7 * 24 * time.Hour
	SessionTTLRemember   = 28 * 24 * time.Hour
	OIDCSessionTTL       = SessionTTLRemember
	DefaultAPIKeyTTL     = 30 * 24 * time.Hour
	PasswordResetTTL     = time.Hour
	MinResetTokenLength  = 20
	APIKeyPrefix         = "bh_"
	MaxAPIKeyNameLength  = 255
	MinAPIKeyPepperBytes = 32
)

// SessionDuration devuelve el TTL de una sesión según "mantener sesión".
func SessionDuration(stayLoggedIn bool) time.Duration {
	if stayLoggedIn {
		return SessionTTLRemember
	}
	return SessionTTL
}

// AuthToken es un token de sesión opaco; solo se guarda su SHA-256.
type AuthToken struct {
	ID        vo.ID
	UserID    vo.ID
	TokenHash []byte
	Role      vo.AuthRole
	ExpiresAt time.Time
}

// Valid indica si el token sigue vigente en now.
func (t *AuthToken) Valid(now time.Time) bool { return now.Before(t.ExpiresAt) }

// Allows indica si el rol del token concede el rol requerido.
// admin concede todo; user concede user y attachments; attachments solo
// attachments.
func (t *AuthToken) Allows(required vo.AuthRole) bool {
	switch t.Role {
	case vo.AuthRoleAdmin:
		return true
	case vo.AuthRoleUser:
		return required == vo.AuthRoleUser || required == vo.AuthRoleAttachments
	case vo.AuthRoleAttachments:
		return required == vo.AuthRoleAttachments
	}
	return false
}

// APIKey es una clave estática "bh_..." almacenada como HMAC-SHA256 con pepper.
type APIKey struct {
	ID         vo.ID
	UserID     vo.ID
	Name       string
	TokenHash  []byte
	ExpiresAt  *time.Time
	LastUsedAt *time.Time
	CreatedAt  time.Time
}

// Validate comprueba la clave.
func (k *APIKey) Validate() error {
	var v domain.Validator
	v.Check(strings.TrimSpace(k.Name) != "", "name", "is required")
	v.Check(utf8.RuneCountInString(k.Name) <= MaxAPIKeyNameLength, "name", "is too long")
	v.Check(len(k.TokenHash) > 0, "token", "is required")
	return v.Err()
}

// Valid indica si la clave sigue vigente en now (sin caducidad = vigente).
func (k *APIKey) Valid(now time.Time) bool {
	return k.ExpiresAt == nil || now.Before(*k.ExpiresAt)
}

// LooksLikeAPIKey indica si un bearer tiene el prefijo de API key.
func LooksLikeAPIKey(bearer string) bool { return strings.HasPrefix(bearer, APIKeyPrefix) }

// PasswordResetToken permite fijar una contraseña nueva una sola vez.
type PasswordResetToken struct {
	ID        vo.ID
	UserID    vo.ID
	TokenHash []byte
	ExpiresAt time.Time
	UsedAt    *time.Time
}

// Usable indica si el token puede usarse en now.
func (t *PasswordResetToken) Usable(now time.Time) bool {
	return t.UsedAt == nil && now.Before(t.ExpiresAt)
}

// MarkUsed consume el token. Devuelve ErrNotFound si no es usable, para no
// distinguir entre token inexistente, usado o caducado.
func (t *PasswordResetToken) MarkUsed(now time.Time) error {
	if !t.Usable(now) {
		return domain.ErrNotFound
	}
	t.UsedAt = &now
	return nil
}
