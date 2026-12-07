package usecases

import "github.com/yedi2309/bravohome-ai/backend/internal/domain"

// errTenantRequired se devuelve si un caso de uso recibe un tenant vacío.
var errTenantRequired = domain.ErrForbidden
