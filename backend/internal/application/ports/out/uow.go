// Package out define los puertos de salida: las interfaces que los casos de
// uso necesitan del exterior (persistencia, búsqueda, almacenamiento,
// mensajería, IA, seguridad). Los adaptadores de internal/adapters/outbound
// los implementan y se cablean en cmd/bravohome (Composition Root).
//
// Regla multi-tenant (OWASP API1 BOLA): todo repositorio de datos de una
// colección recibe un vo.TenantID obligatorio y filtra por group_id. Un
// TenantID cero debe rechazarse con domain.ErrForbidden. Los repositorios de
// identidad (usuarios y credenciales) están ligados al usuario, no a la
// colección, y lo documentan en su interfaz.
package out

import (
	"context"
	"time"
)

// UnitOfWork ejecuta fn en una transacción atómica. Los repositorios usados
// con el ctx recibido participan en ella. Si fn devuelve error o entra en
// pánico se revierte todo.
type UnitOfWork interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// Clock abstrae el reloj para tests deterministas.
type Clock interface {
	Now() time.Time
}

// SystemClock es el reloj real.
type SystemClock struct{}

// Now devuelve la hora actual en UTC.
func (SystemClock) Now() time.Time { return time.Now().UTC() }
