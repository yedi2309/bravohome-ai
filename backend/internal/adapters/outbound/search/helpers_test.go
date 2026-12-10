package search_test

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/repo"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/usecases"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	_ "github.com/yedi2309/bravohome-ai/backend/internal/infrastructure/sqlite"
)

const postgresEnv = "BRAVOHOME_TEST_POSTGRES_DSN"

type env struct {
	db *persistence.DB
	r  *repo.Repositories
}

// eachDialect ejecuta fn en SQLite y, si hay DSN, en PostgreSQL.
func eachDialect(t *testing.T, fn func(t *testing.T, e *env)) {
	t.Helper()
	t.Run(persistence.DriverSQLite, func(t *testing.T) {
		dsn := filepath.Join(t.TempDir(), "bh.db") + "?_pragma=busy_timeout=5000&_pragma=journal_mode=WAL"
		fn(t, openEnv(t, persistence.DriverSQLite, dsn))
	})
	t.Run(persistence.DriverPostgres, func(t *testing.T) {
		admin := os.Getenv(postgresEnv)
		if admin == "" {
			t.Skipf("%s no definido: tests de PostgreSQL omitidos", postgresEnv)
		}
		fn(t, openEnv(t, persistence.DriverPostgres, freshPostgres(t, admin)))
	})
}

func sqliteEnv(t *testing.T) *env {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "bh.db") + "?_pragma=busy_timeout=5000&_pragma=journal_mode=WAL"
	return openEnv(t, persistence.DriverSQLite, dsn)
}

func openEnv(t *testing.T, driver, dsn string) *env {
	t.Helper()
	db, err := persistence.Open(context.Background(), driver, dsn)
	if err != nil {
		t.Fatalf("open %s: %v", driver, err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &env{db: db, r: repo.New(db.Client, driver)}
}

func freshPostgres(t *testing.T, adminDSN string) string {
	t.Helper()
	admin, err := sql.Open("pgx", adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	name := "bh_search_" + strings.ReplaceAll(vo.NewID().String(), "-", "")[:16]
	if _, err := admin.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)")
		_ = admin.Close()
	})
	u, err := url.Parse(adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}

// collection es una colección inicializada.
type collection struct {
	tenant   vo.TenantID
	itemType vo.ID
}

func newCollection(t *testing.T, e *env) collection {
	t.Helper()
	ctx := context.Background()
	short := strings.ReplaceAll(vo.NewID().String(), "-", "")[:10]
	owner, err := e.r.Users.Create(ctx, identity.User{
		Name: "Owner", Email: vo.MustEmail(short + "@example.com"), PasswordHash: "$argon2id$test",
	})
	if err != nil {
		t.Fatal(err)
	}
	g, err := e.r.Groups.Create(ctx, identity.Group{Name: "Casa", Currency: "EUR"}, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	c := collection{tenant: g.Tenant()}
	if err := usecases.NewGroupBootstrap(e.r.UoW, e.r.EntityTypes, e.r.Entities, e.r.Tags, false).Bootstrap(ctx, c.tenant); err != nil {
		t.Fatal(err)
	}
	types, err := e.r.EntityTypes.List(ctx, c.tenant)
	if err != nil {
		t.Fatal(err)
	}
	for _, ty := range types {
		if !ty.IsLocation {
			c.itemType = ty.ID
		}
	}
	return c
}

func (c collection) item(t *testing.T, e *env, mutate func(*entity.Entity)) entity.Entity {
	t.Helper()
	ent := entity.Entity{GroupID: c.tenant, TypeID: c.itemType, Name: "Item", Quantity: 1}
	mutate(&ent)
	created, err := e.r.Entities.Create(context.Background(), c.tenant, ent)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func idSet(ids []vo.ID) map[vo.ID]bool {
	m := make(map[vo.ID]bool, len(ids))
	for _, id := range ids {
		m[id] = true
	}
	return m
}

// tag crea una etiqueta en la colección y se la asigna a la entidad.
func (c collection) tag(t *testing.T, e *env, entityID vo.ID, name string) taxonomy.Tag {
	t.Helper()
	ctx := context.Background()
	tag, err := e.r.Tags.Create(ctx, c.tenant, taxonomy.Tag{GroupID: c.tenant, Name: name})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.r.Entities.SetTags(ctx, c.tenant, entityID, []vo.ID{tag.ID}); err != nil {
		t.Fatal(err)
	}
	return tag
}
