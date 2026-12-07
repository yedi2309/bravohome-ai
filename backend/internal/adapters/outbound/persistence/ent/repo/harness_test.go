package repo_test

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/repo"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/usecases"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	_ "github.com/yedi2309/bravohome-ai/backend/internal/infrastructure/sqlite"
)

// postgresEnv es la variable con el DSN de un PostgreSQL con permiso
// CREATEDB. Si no está definida, los tests solo se ejecutan sobre SQLite.
const postgresEnv = "BRAVOHOME_TEST_POSTGRES_DSN"

// env es una base de datos migrada y lista para un test.
type env struct {
	dialect string
	db      *persistence.DB
	r       *repo.Repositories
}

// eachDialect ejecuta fn contra SQLite y, si hay DSN, contra PostgreSQL. Cada
// ejecución recibe una base de datos nueva.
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

func openEnv(t *testing.T, driver, dsn string) *env {
	t.Helper()
	db, err := persistence.Open(context.Background(), driver, dsn)
	if err != nil {
		t.Fatalf("open %s: %v", driver, err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &env{dialect: driver, db: db, r: repo.New(db.Client, driver)}
}

// freshPostgres crea una base de datos efímera y devuelve su DSN.
func freshPostgres(t *testing.T, adminDSN string) string {
	t.Helper()
	admin, err := sql.Open("pgx", adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	name := "bh_test_" + strings.ReplaceAll(vo.NewID().String(), "-", "")[:16]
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

// fixture es una colección inicializada con su propietario.
type fixture struct {
	tenant   vo.TenantID
	owner    identity.User
	itemType entity.EntityType
	locType  entity.EntityType
}

func newFixture(t *testing.T, e *env) fixture {
	t.Helper()
	ctx := context.Background()
	short := strings.ReplaceAll(vo.NewID().String(), "-", "")[:10]
	owner, err := e.r.Users.Create(ctx, identity.User{
		Name: "Owner " + short, Email: vo.MustEmail(short + "@example.com"), PasswordHash: "$argon2id$test",
	})
	if err != nil {
		t.Fatal(err)
	}
	g, err := e.r.Groups.Create(ctx, identity.Group{Name: "Casa " + short, Currency: "EUR"}, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{tenant: g.Tenant(), owner: owner}
	boot := usecases.NewGroupBootstrap(e.r.UoW, e.r.EntityTypes, e.r.Entities, e.r.Tags, true)
	if err := boot.Bootstrap(ctx, f.tenant); err != nil {
		t.Fatal(err)
	}
	types, err := e.r.EntityTypes.List(ctx, f.tenant)
	if err != nil {
		t.Fatal(err)
	}
	for _, et := range types {
		if et.IsLocation {
			f.locType = et
		} else {
			f.itemType = et
		}
	}
	return f
}

// newEntity crea una entidad con el siguiente Asset ID.
func (f fixture) newEntity(t *testing.T, e *env, name string, isLocation bool, parent, location *vo.ID) entity.Entity {
	t.Helper()
	ctx := context.Background()
	typeID := f.itemType.ID
	if isLocation {
		typeID = f.locType.ID
	}
	asset, err := e.r.Entities.NextAssetID(ctx, f.tenant)
	if err != nil {
		t.Fatal(err)
	}
	ent := entity.Entity{
		GroupID: f.tenant, TypeID: typeID, Name: name, Quantity: 1,
		ParentID: parent, LocationID: location, AssetID: asset,
	}
	if err := ent.Validate(); err != nil {
		t.Fatal(err)
	}
	created, err := e.r.Entities.Create(ctx, f.tenant, ent)
	if err != nil {
		t.Fatalf("create %q: %v", name, err)
	}
	return created
}

func (f fixture) location(t *testing.T, e *env, name string) entity.Entity {
	t.Helper()
	return f.newEntity(t, e, name, true, nil, nil)
}

func wantErr(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("expected %v, got %v", target, err)
	}
}

func ptr(id vo.ID) *vo.ID { return &id }

func isValidation(err error) bool { return errors.Is(err, domain.ErrValidation) }

func errorsIs(err, target error) bool { return errors.Is(err, target) }

func membershipOf(user vo.ID, tenant vo.TenantID) identity.Membership {
	return identity.Membership{UserID: user, GroupID: tenant, Role: vo.RoleUser}
}
