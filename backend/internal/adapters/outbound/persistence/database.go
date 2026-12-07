// Package persistence abre la base de datos (SQLite3 o PostgreSQL), aplica
// las migraciones y crea el cliente Ent que usan los repositorios.
//
// El driver "sqlite3" lo registra internal/infrastructure/sqlite; el
// Composition Root debe importarlo. "pgx" lo registra pgx/v5/stdlib.
package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "github.com/jackc/pgx/v5/stdlib" // registra el driver "pgx"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/migrations"
)

// Drivers admitidos en BRAVOHOME_DATABASE_DRIVER.
const (
	DriverSQLite   = migrations.SQLite3
	DriverPostgres = migrations.Postgres
)

// DB agrupa la conexión, su dialecto y el cliente Ent.
type DB struct {
	SQL     *sql.DB
	Dialect string
	Client  *gen.Client
}

// Open abre la base de datos, comprueba la conexión, aplica las migraciones y
// crea el cliente Ent.
func Open(ctx context.Context, driver, dsn string) (*DB, error) {
	var (
		db  *sql.DB
		err error
	)
	switch driver {
	case DriverSQLite:
		db, err = sql.Open("sqlite3", sqliteDSN(dsn))
	case DriverPostgres:
		db, err = sql.Open("pgx", dsn)
	default:
		return nil, fmt.Errorf("persistence: unsupported driver %q", driver)
	}
	if err != nil {
		return nil, fmt.Errorf("persistence: open: %w", err)
	}
	if driver == DriverPostgres {
		db.SetMaxOpenConns(25)
		db.SetMaxIdleConns(5)
		db.SetConnMaxIdleTime(5 * time.Minute)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("persistence: ping: %w", err)
	}
	if _, err := migrations.Up(ctx, db, driver); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &DB{SQL: db, Dialect: driver, Client: NewClient(db, driver)}, nil
}

// NewClient crea un cliente Ent sobre una conexión existente.
func NewClient(db *sql.DB, driver string) *gen.Client {
	d := dialect.SQLite
	if driver == DriverPostgres {
		d = dialect.Postgres
	}
	return gen.NewClient(gen.Driver(entsql.OpenDB(d, db)))
}

// Close cierra el cliente y la conexión.
func (d *DB) Close() error { return d.Client.Close() }

// sqliteDSN añade _txlock=immediate para que las transacciones de escritura
// tomen el bloqueo al empezar y no fallen con SQLITE_BUSY al promocionarse.
func sqliteDSN(dsn string) string {
	if strings.Contains(dsn, "_txlock=") {
		return dsn
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + "_txlock=immediate"
}
