// Command schemadump imprime el SQL necesario para llevar una base de datos
// al esquema Ent actual. Contra una base vacía produce la migración inicial;
// contra una base migrada a la última versión produce la siguiente migración.
//
//	go run ./cmd/tools/schemadump -driver sqlite3 -dsn ./tmp.db
//	go run ./cmd/tools/schemadump -driver postgres -dsn postgres://...
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/schema"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen"
	_ "github.com/yedi2309/bravohome-ai/backend/internal/infrastructure/sqlite"
)

func main() {
	driver := flag.String("driver", "sqlite3", "sqlite3 | postgres")
	dsn := flag.String("dsn", "", "cadena de conexión")
	flag.Parse()
	if err := run(context.Background(), *driver, *dsn); err != nil {
		fmt.Fprintln(os.Stderr, "schemadump:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, driver, dsn string) error {
	sqlDriver, entDialect := "sqlite3", dialect.SQLite
	if driver == "postgres" {
		sqlDriver, entDialect = "pgx", dialect.Postgres
	}
	db, err := sql.Open(sqlDriver, dsn)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	client := gen.NewClient(gen.Driver(entsql.OpenDB(entDialect, db)))
	return client.Schema.WriteTo(ctx, os.Stdout, schema.WithDropIndex(true), schema.WithDropColumn(true))
}
