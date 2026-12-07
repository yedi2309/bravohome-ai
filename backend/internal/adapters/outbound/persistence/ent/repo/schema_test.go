package repo_test

import (
	"bytes"
	"context"
	"database/sql"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"entgo.io/ent/dialect/sql/schema"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/migrations"
)

var ddl = regexp.MustCompile(`(?i)\b(CREATE|ALTER|DROP)\b`)

// TestSchemaMatchesMigrations garantiza que las migraciones Goose producen
// exactamente el esquema que declara Ent, en ambos dialectos (ADR-004).
func TestSchemaMatchesMigrations(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		var buf bytes.Buffer

		err := e.db.Client.Schema.WriteTo(context.Background(), &buf,
			schema.WithDropIndex(true), schema.WithDropColumn(true))

		if err != nil {
			t.Fatal(err)
		}
		if ddl.Match(buf.Bytes()) {
			t.Fatalf("las migraciones no coinciden con ent/schema; diferencia:\n%s", buf.String())
		}
	})
}

func TestMigrationVersionsAreIdentical(t *testing.T) {
	sqlite, err := migrations.Versions(migrations.SQLite3)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := migrations.Versions(migrations.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	if len(sqlite) == 0 || !slices.Equal(sqlite, pg) {
		t.Fatalf("versiones distintas: sqlite3=%v postgres=%v", sqlite, pg)
	}
}

func TestMigrationsAreIdempotent(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		v1, err := migrations.Up(context.Background(), e.db.SQL, e.dialect)
		if err != nil {
			t.Fatal(err)
		}
		v2, err := migrations.Up(context.Background(), e.db.SQL, e.dialect)
		if err != nil || v1 != v2 || v1 < 2 {
			t.Fatalf("v1=%d v2=%d err=%v", v1, v2, err)
		}
	})
}

// TestBhFoldIsEquivalent comprueba que bh_fold pliega igual en ambos motores.
func TestBhFoldIsEquivalent(t *testing.T) {
	cases := map[string]string{
		"Ñandú Café":          "nandu cafe",
		"ÁRBOL Pingüino":      "arbol pinguino",
		"Garçon Žluťoučký":    "garcon zlutoucky",
		"Lámpara del SALÓN 2": "lampara del salon 2",
	}
	eachDialect(t, func(t *testing.T, e *env) {
		for in, want := range cases {
			var got string
			q := "SELECT bh_fold(?)"
			if e.dialect == persistence.DriverPostgres {
				q = "SELECT bh_fold($1)"
			}
			if err := e.db.SQL.QueryRow(q, in).Scan(&got); err != nil || got != want {
				t.Errorf("bh_fold(%q) = %q, %v; want %q", in, got, err, want)
			}
		}
	})
}

func TestForeignKeysAreEnforced(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		q := "INSERT INTO entity_fields (id, created_at, updated_at, name, type, entity_id) VALUES (?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 'x', 'text', ?)"
		if e.dialect == persistence.DriverPostgres {
			q = "INSERT INTO entity_fields (id, created_at, updated_at, name, type, entity_id) VALUES ($1, now(), now(), 'x', 'text', $2)"
		}
		_, err := e.db.SQL.Exec(q, "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222")
		if err == nil {
			t.Fatal("una clave foránea inexistente debe rechazarse")
		}
	})
}

// TestSchemaDiffDetectsDrift comprueba el propio detector: contra una base sin
// migrar, Ent debe proponer DDL.
func TestSchemaDiffDetectsDrift(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var buf bytes.Buffer

	err = persistence.NewClient(db, persistence.DriverSQLite).Schema.WriteTo(context.Background(), &buf)

	if err != nil || !ddl.Match(buf.Bytes()) {
		t.Fatalf("se esperaba DDL contra una base vacía: %v\n%s", err, buf.String())
	}
}
