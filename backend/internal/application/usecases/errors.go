package usecases

import (
	"errors"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// errTenantRequired se devuelve si un caso de uso recibe un tenant vacío.
var errTenantRequired = domain.ErrForbidden

// ErrFeatureUnavailable indica que la función depende de un servicio no
// configurado (p. ej. el envío de notificaciones). HTTP lo traduce a 503.
var ErrFeatureUnavailable = errors.New("feature is not available")

// ErrDeliveryFailed indica que un servicio externo (notifier) no aceptó el
// mensaje. HTTP lo traduce a 502 sin detalles del destino.
var ErrDeliveryFailed = errors.New("notification could not be delivered")

// memberOf exige un actor completo con token de rol user (no attachments).
func memberOf(actor interface {
	Validate() error
	RequireUserToken() error
},
) error {
	if err := actor.Validate(); err != nil {
		return err
	}
	return actor.RequireUserToken()
}
