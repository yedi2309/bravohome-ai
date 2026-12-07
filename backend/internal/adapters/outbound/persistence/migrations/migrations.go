// Package migrations embebe las migraciones Goose duales. Cada versión existe
// en sqlite3/ y en postgres/ con el mismo número y efecto funcional (ADR-004).
//
// Flujo para un cambio de esquema:
//  1. modificar ent/schema y regenerar (task db:generate);
//  2. obtener el SQL con `go run ./cmd/tools/schemadump -driver <d> -dsn <dsn>`
//     contra una base migrada a la última versión;
//  3. crear NNNNN_nombre.sql en ambos directorios;
//  4. TestSchemaMatchesMigrations verifica que no queda diferencia.
package migrations

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
)

//go:embed sqlite3/*.sql postgres/*.sql
var files embed.FS

// Dialectos admitidos (coinciden con los nombres de driver de database/sql
// que usa BravoHome y con los dialectos de Ent).
const (
	SQLite3  = "sqlite3"
	Postgres = "postgres"
)

func provider(db *sql.DB, dialect string) (*goose.Provider, error) {
	var d database.Dialect
	switch dialect {
	case SQLite3:
		d = database.DialectSQLite3
	case Postgres:
		d = database.DialectPostgres
	default:
		return nil, fmt.Errorf("migrations: unsupported dialect %q", dialect)
	}
	sub, err := fs.Sub(files, dialect)
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(d, db, sub)
}

// Up aplica todas las migraciones pendientes y devuelve la versión final.
func Up(ctx context.Context, db *sql.DB, dialect string) (int64, error) {
	p, err := provider(db, dialect)
	if err != nil {
		return 0, err
	}
	if _, err := p.Up(ctx); err != nil {
		return 0, fmt.Errorf("migrations: up: %w", err)
	}
	return p.GetDBVersion(ctx)
}

// Versions devuelve las versiones disponibles para un dialecto.
func Versions(dialect string) ([]int64, error) {
	sub, err := fs.Sub(files, dialect)
	if err != nil {
		return nil, err
	}
	srcs, err := fs.Glob(sub, "*.sql")
	if err != nil {
		return nil, err
	}
	out := make([]int64, 0, len(srcs))
	for _, s := range srcs {
		v, err := goose.NumericComponent(s)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}
