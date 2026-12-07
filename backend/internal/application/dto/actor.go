// Package dto define los comandos, consultas y respuestas de los casos de uso.
//
// Los adaptadores de entrada nunca enlazan entidades de dominio ni modelos de
// Ent al cuerpo HTTP: decodifican en estos tipos (OWASP API3 BOPLA). Cada
// comando que llega del exterior tiene un método Validate.
package dto

import (
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Actor es quién ejecuta un caso de uso y en qué colección. Lo construye el
// middleware de autenticación y tenant; los casos de uso lo reciben siempre y
// vuelven a comprobar permisos (defensa en profundidad).
type Actor struct {
	UserID    vo.ID
	Tenant    vo.TenantID
	Role      vo.MembershipRole
	TokenRole vo.AuthRole
	TokenID   vo.ID
	ViaAPIKey bool
	// SessionExpiresAt es la caducidad de la sesión o API key usada (cero si
	// no caduca). Refresh la usa para conservar "mantener sesión".
	SessionExpiresAt time.Time
}

// Validate comprueba que el actor está completo.
func (a Actor) Validate() error {
	if a.UserID.IsZero() || a.Tenant.IsZero() || !a.Role.Valid() {
		return domain.ErrUnauthorized
	}
	return nil
}

// RequireOwner devuelve ErrForbidden si el actor no es propietario.
func (a Actor) RequireOwner() error {
	if err := a.Validate(); err != nil {
		return err
	}
	if !a.Role.IsOwner() {
		return domain.ErrForbidden
	}
	return nil
}

// RequireUserToken exige un token con rol user (no solo attachments).
func (a Actor) RequireUserToken() error {
	if a.TokenRole != vo.AuthRoleUser && a.TokenRole != vo.AuthRoleAdmin {
		return domain.ErrForbidden
	}
	return nil
}
