package identity

import (
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Límites de una invitación.
const (
	MinInvitationUses = 1
	MaxInvitationUses = 100
)

// Invitation permite unirse a una colección. Solo se guarda el hash del token.
type Invitation struct {
	ID        vo.ID
	GroupID   vo.TenantID
	TokenHash []byte
	ExpiresAt time.Time
	Uses      int
}

// Validate comprueba las invariantes de la invitación.
func (i *Invitation) Validate() error {
	var v domain.Validator
	v.Check(!i.GroupID.IsZero(), "groupId", "is required")
	v.Check(len(i.TokenHash) > 0, "token", "is required")
	v.Check(!i.ExpiresAt.IsZero(), "expiresAt", "is required")
	v.Check(i.Uses >= 0 && i.Uses <= MaxInvitationUses, "uses", "must be between 1 and 100")
	return v.Err()
}

// ValidateNew comprueba una invitación recién creada (usos 1..100, futura).
func (i *Invitation) ValidateNew(now time.Time) error {
	var v domain.Validator
	v.Merge("", i.Validate())
	v.Check(i.Uses >= MinInvitationUses, "uses", "must be between 1 and 100")
	v.Check(i.ExpiresAt.After(now), "expiresAt", "must be in the future")
	return v.Err()
}

// Usable indica si la invitación puede aceptarse en now.
func (i *Invitation) Usable(now time.Time) bool {
	return i.Uses > 0 && now.Before(i.ExpiresAt)
}

// Consume descuenta un uso. Devuelve ErrNotFound si está caducada o agotada,
// para no revelar a un tercero si el token existió.
func (i *Invitation) Consume(now time.Time) error {
	if !i.Usable(now) {
		return domain.ErrNotFound
	}
	i.Uses--
	return nil
}
