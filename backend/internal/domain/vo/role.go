package vo

import "github.com/yedi2309/bravohome-ai/backend/internal/domain"

// MembershipRole es el rol de un usuario dentro de una colección.
type MembershipRole string

const (
	RoleUser  MembershipRole = "user"
	RoleOwner MembershipRole = "owner"
)

// ParseMembershipRole valida un rol de pertenencia.
func ParseMembershipRole(s string) (MembershipRole, error) {
	r := MembershipRole(s)
	if !r.Valid() {
		return "", domain.NewValidation("role", "must be user or owner")
	}
	return r, nil
}

// Valid indica si el rol es conocido.
func (r MembershipRole) Valid() bool { return r == RoleUser || r == RoleOwner }

// IsOwner indica si el rol es propietario.
func (r MembershipRole) IsOwner() bool { return r == RoleOwner }

func (r MembershipRole) String() string { return string(r) }

// AuthRole es el alcance de un token de sesión.
//   - user: acceso completo a la API en nombre del usuario.
//   - attachments: solo descarga de adjuntos e iconos (se admite en query).
//   - admin: reservado para administración del servidor.
type AuthRole string

const (
	AuthRoleAdmin       AuthRole = "admin"
	AuthRoleUser        AuthRole = "user"
	AuthRoleAttachments AuthRole = "attachments"
)

// Valid indica si el rol de token es conocido.
func (r AuthRole) Valid() bool {
	switch r {
	case AuthRoleAdmin, AuthRoleUser, AuthRoleAttachments:
		return true
	}
	return false
}

func (r AuthRole) String() string { return string(r) }
