package identity

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// MaxGroupNameLength limita el nombre de una colección.
const MaxGroupNameLength = 255

// Group es una colección de inventario: la unidad de aislamiento multi-tenant.
type Group struct {
	ID        vo.ID
	Name      string
	Currency  vo.CurrencyCode
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Tenant devuelve el TenantID de la colección.
func (g *Group) Tenant() vo.TenantID { return vo.MustTenantID(g.ID) }

// Validate comprueba las invariantes de la colección.
func (g *Group) Validate() error {
	var v domain.Validator
	v.Check(!g.ID.IsZero(), "id", "is required")
	v.Check(strings.TrimSpace(g.Name) != "", "name", "is required")
	v.Check(utf8.RuneCountInString(g.Name) <= MaxGroupNameLength, "name", "is too long")
	_, err := vo.ParseCurrencyCode(string(g.Currency))
	v.Merge("", err)
	return v.Err()
}

// Membership une un usuario a una colección con un rol.
type Membership struct {
	UserID  vo.ID
	GroupID vo.TenantID
	Role    vo.MembershipRole
}

// IsOwner indica si la pertenencia es de propietario.
func (m Membership) IsOwner() bool { return m.Role.IsOwner() }

// CheckRemoveMember valida expulsar a un miembro de una colección.
// El actor debe ser propietario y no puede dejar la colección sin ningún
// propietario.
func CheckRemoveMember(actor, target Membership, owners int) error {
	if !actor.IsOwner() {
		return domain.ErrForbidden
	}
	if target.IsOwner() && owners <= 1 {
		return domain.NewValidation("userId", "cannot remove the last owner of the collection")
	}
	return nil
}

// CheckDeleteGroup valida borrar una colección: solo un propietario, y nunca la
// última colección del actor (quedaría sin colecciones).
func CheckDeleteGroup(actor Membership, actorGroupCount int) error {
	if !actor.IsOwner() {
		return domain.ErrForbidden
	}
	if actorGroupCount <= 1 {
		return domain.NewValidation("group", "cannot delete your last collection")
	}
	return nil
}
