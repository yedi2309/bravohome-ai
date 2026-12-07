package sqlite_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/infrastructure/sqlite"
)

func open(t *testing.T, dsnSuffix string) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open(sqlite.DriverName, path+dsnSuffix)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestForeignKeysEnabledOnEveryConnection(t *testing.T) {
	db := open(t, "?_pragma=busy_timeout=999&_pragma=journal_mode=WAL&_fk=1&_time_format=sqlite")
	db.SetMaxOpenConns(3)
	ctx := context.Background()

	for range 3 {
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var on int
		if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&on); err != nil || on != 1 {
			t.Fatalf("foreign_keys=%d err=%v", on, err)
		}
		defer func() { _ = conn.Close() }()
	}
}

func TestForeignKeyViolationIsRejected(t *testing.T) {
	db := open(t, "")
	ctx := context.Background()
	for _, stmt := range []string{
		"CREATE TABLE parent (id INTEGER PRIMARY KEY)",
		"CREATE TABLE child (id INTEGER PRIMARY KEY, parent_id INTEGER NOT NULL REFERENCES parent(id))",
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}

	_, err := db.ExecContext(ctx, "INSERT INTO child (id, parent_id) VALUES (1, 99)")

	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "foreign key") {
		t.Fatalf("expected FK violation, got %v", err)
	}
}

func TestWALJournalMode(t *testing.T) {
	db := open(t, "?_pragma=journal_mode=WAL")
	var mode string
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode=%q err=%v", mode, err)
	}
}

func TestBhFoldSQL(t *testing.T) {
	db := open(t, "")
	cases := map[string]string{
		"Ñandú Café":       "nandu cafe",
		"ÁRBOL Pingüino":   "arbol pinguino",
		"Garçon Øre Ärger": "garcon øre arger",
		"plain ascii 123":  "plain ascii 123",
		"":                 "",
	}
	for in, want := range cases {
		var got string
		if err := db.QueryRow("SELECT bh_fold(?)", in).Scan(&got); err != nil || got != want {
			t.Errorf("bh_fold(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	var null sql.NullString
	if err := db.QueryRow("SELECT bh_fold(NULL)").Scan(&null); err != nil || null.Valid {
		t.Fatalf("bh_fold(NULL) must be NULL: %v %v", null, err)
	}
	var num string
	if err := db.QueryRow("SELECT bh_fold(42)").Scan(&num); err != nil || num != "42" {
		t.Fatalf("bh_fold(42) = %q %v", num, err)
	}
	var blob string
	if err := db.QueryRow("SELECT bh_fold(CAST('ÉTÉ' AS BLOB))").Scan(&blob); err != nil || blob != "ete" {
		t.Fatalf("bh_fold(blob) = %q %v", blob, err)
	}
}

func TestBhFoldMatchesInWhere(t *testing.T) {
	db := open(t, "")
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, "CREATE TABLE e (name TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO e (name) VALUES ('Lámpara del Salón'), ('Taladro')"); err != nil {
		t.Fatal(err)
	}
	var n int
	err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM e WHERE bh_fold(name) LIKE '%' || bh_fold(?) || '%'", "SALON").Scan(&n)
	if err != nil || n != 1 {
		t.Fatalf("accent-insensitive search found %d, %v", n, err)
	}
}

func TestCleanDSN(t *testing.T) {
	cases := map[string]string{
		"./a.db":                     "./a.db",
		"./a.db?_fk=1":               "./a.db",
		"./a.db?_fk=1&cache=shared":  "./a.db",
		"./a.db?_pragma=x%3D1&_fk=1": "./a.db?_pragma=x%3D1",
		"./a.db?%zz":                 "./a.db?%zz",
	}
	for in, want := range cases {
		if got := sqlite.CleanDSN(in); got != want {
			t.Errorf("CleanDSN(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzFold(f *testing.F) {
	for _, s := range []string{"Ñandú", "ÅÄÖ", "\xff", "ﬁ"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		once := sqlite.Fold(s)
		if utf8.ValidString(s) && !utf8.ValidString(once) {
			t.Fatalf("invalid UTF-8 from valid input %q", s)
		}
		if twice := sqlite.Fold(once); utf8.ValidString(s) && twice != once {
			t.Fatalf("not idempotent: %q -> %q -> %q", s, once, twice)
		}
	})
}
