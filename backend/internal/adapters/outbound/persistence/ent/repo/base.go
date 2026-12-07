// Package repo implementa los 14 repositorios y la UnitOfWork de los puertos
// de salida sobre Ent, para SQLite3 y PostgreSQL.
//
// Reglas de seguridad (OWASP API1 BOLA, ADR-010):
//   - todo método con vo.TenantID rechaza el tenant cero (ErrForbidden) y
//     filtra por group_id;
//   - toda referencia a otra fila (padre, ubicación, tipo, etiquetas,
//     plantilla) se comprueba dentro de la misma colección antes de escribir;
//   - un registro de otra colección se trata igual que uno inexistente
//     (ErrNotFound), para no revelar su existencia.
package repo

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Dialectos admitidos.
const (
	DialectSQLite   = "sqlite3"
	DialectPostgres = "postgres"
)

// base es el núcleo compartido por todos los repositorios.
type base struct {
	client  *gen.Client
	dialect string
}

type txKey struct{}

// c devuelve el cliente de la transacción en curso, si la hay.
func (b *base) c(ctx context.Context) *gen.Client {
	if tx, ok := ctx.Value(txKey{}).(*gen.Tx); ok {
		return tx.Client()
	}
	return b.client
}

// inTx ejecuta fn en la transacción del contexto o abre una nueva.
func (b *base) inTx(ctx context.Context, fn func(ctx context.Context, c *gen.Client) error) error {
	return (&unitOfWork{b}).WithinTx(ctx, func(ctx context.Context) error {
		return fn(ctx, b.c(ctx))
	})
}

// sql adapta los marcadores ? al dialecto ($1, $2... en PostgreSQL).
func (b *base) sql(query string) string {
	if b.dialect != DialectPostgres {
		return query
	}
	var sb strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			sb.WriteString("$" + strconv.Itoa(n))
			continue
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

// unitOfWork implementa out.UnitOfWork guardando la *gen.Tx en el contexto.
// Las llamadas anidadas reutilizan la transacción exterior.
type unitOfWork struct{ *base }

var _ out.UnitOfWork = (*unitOfWork)(nil)

// WithinTx ejecuta fn de forma atómica.
func (u *unitOfWork) WithinTx(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	if _, ok := ctx.Value(txKey{}).(*gen.Tx); ok {
		return fn(ctx)
	}
	tx, err := u.client.Tx(ctx)
	if err != nil {
		return fmt.Errorf("repo: begin tx: %w", err)
	}
	defer func() {
		if r := recover(); r != nil {
			_ = tx.Rollback()
			panic(r)
		}
	}()
	if err := fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return mapErr(err)
	}
	return nil
}

// --- Conversión de errores --------------------------------------------------

// mapErr traduce errores de Ent a errores de dominio.
func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case gen.IsNotFound(err):
		return domain.ErrNotFound
	case gen.IsConstraintError(err):
		return fmt.Errorf("%w: %w", domain.ErrConflict, err)
	case gen.IsValidationError(err):
		return fmt.Errorf("%w: %w", domain.ErrValidation, err)
	case gen.IsNotSingular(err):
		return fmt.Errorf("%w: %w", domain.ErrConflict, err)
	}
	return err
}

// affected convierte un recuento de filas cero en ErrNotFound.
func affected(n int, err error) error {
	if err != nil {
		return mapErr(err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// --- Conversión de tipos ----------------------------------------------------

// gid valida el tenant y devuelve su UUID.
func gid(t vo.TenantID) (uuid.UUID, error) {
	if t.IsZero() {
		return uuid.Nil, domain.ErrForbidden
	}
	return uuid.UUID(t.ID()), nil
}

func toUUID(id vo.ID) uuid.UUID { return uuid.UUID(id) }

func fromUUID(u uuid.UUID) vo.ID { return vo.ID(u) }

func toUUIDs(ids []vo.ID) []uuid.UUID {
	out := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		out[i] = toUUID(id)
	}
	return out
}

func fromUUIDs(ids []uuid.UUID) []vo.ID {
	out := make([]vo.ID, len(ids))
	for i, id := range ids {
		out[i] = fromUUID(id)
	}
	return out
}

func toUUIDPtr(p *vo.ID) *uuid.UUID {
	if p == nil {
		return nil
	}
	u := toUUID(*p)
	return &u
}

func fromUUIDPtr(p *uuid.UUID) *vo.ID {
	if p == nil {
		return nil
	}
	id := fromUUID(*p)
	return &id
}

func tenantOf(u uuid.UUID) vo.TenantID { return vo.MustTenantID(fromUUID(u)) }

// newID devuelve id o uno nuevo si es cero.
func newID(id vo.ID) uuid.UUID {
	if id.IsZero() {
		return uuid.New()
	}
	return toUUID(id)
}

func dateToPtr(d vo.DateOnly) *time.Time {
	if d.IsZero() {
		return nil
	}
	t := d.Time()
	return &t
}

func dateFromPtr(t *time.Time) vo.DateOnly {
	if t == nil {
		return vo.DateOnly{}
	}
	return vo.DateOf(t.UTC())
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func stringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// unique elimina duplicados conservando el orden.
func unique(ids []vo.ID) []vo.ID {
	seen := make(map[vo.ID]struct{}, len(ids))
	out := make([]vo.ID, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

// errReference indica una referencia a una fila inexistente o de otra
// colección. Se expone como error de validación del campo.
func errReference(field string) error {
	return domain.NewValidation(field, "references a record that does not exist in this collection")
}
