package vo

import "github.com/yedi2309/bravohome-ai/backend/internal/domain"

// TenantID identifica una colección (group). Es un tipo distinto de ID para
// que el compilador impida pasar por error el ID de otra entidad allí donde se
// exige el aislamiento multi-tenant (OWASP API1 BOLA). Su valor cero no es
// válido: los repositorios rechazan un TenantID cero.
type TenantID struct {
	id ID
}

// NewTenantID construye un TenantID; falla si id es cero.
func NewTenantID(id ID) (TenantID, error) {
	if id.IsZero() {
		return TenantID{}, domain.NewValidation("tenant", "is required")
	}
	return TenantID{id: id}, nil
}

// ParseTenantID parsea un UUID como TenantID.
func ParseTenantID(s string) (TenantID, error) {
	id, err := ParseID(s)
	if err != nil {
		return TenantID{}, domain.NewValidation("tenant", "must be a UUID")
	}
	return NewTenantID(id)
}

// MustTenantID es NewTenantID que entra en pánico; solo para tests.
func MustTenantID(id ID) TenantID {
	t, err := NewTenantID(id)
	if err != nil {
		panic(err)
	}
	return t
}

// ID devuelve el identificador subyacente del grupo.
func (t TenantID) ID() ID { return t.id }

// IsZero indica si el TenantID no se ha inicializado.
func (t TenantID) IsZero() bool { return t.id.IsZero() }

func (t TenantID) String() string { return t.id.String() }
