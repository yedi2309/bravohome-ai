package usecases_test

import (
	"context"
	"errors"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/usecases"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Fakes en memoria: embeben la interfaz para satisfacerla e implementan solo
// los métodos que usa el caso de uso (los demás entrarían en pánico).

type fakeUoW struct{ calls int }

func (f *fakeUoW) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	f.calls++
	return fn(ctx)
}

type fakeTypes struct {
	out.EntityTypeRepository
	created []entity.EntityType
	err     error
}

func (f *fakeTypes) Create(_ context.Context, _ vo.TenantID, t entity.EntityType) (entity.EntityType, error) {
	if f.err != nil {
		return entity.EntityType{}, f.err
	}
	f.created = append(f.created, t)
	return t, nil
}

type fakeEntities struct {
	out.EntityRepository
	created []entity.Entity
	failAt  int
}

func (f *fakeEntities) NextAssetID(context.Context, vo.TenantID) (vo.AssetID, error) {
	return vo.AssetID(len(f.created) + 1), nil
}

func (f *fakeEntities) Create(_ context.Context, _ vo.TenantID, e entity.Entity) (entity.Entity, error) {
	if f.failAt > 0 && len(f.created)+1 == f.failAt {
		return entity.Entity{}, domain.ErrConflict
	}
	f.created = append(f.created, e)
	return e, nil
}

type fakeTags struct {
	out.TagRepository
	created []taxonomy.Tag
	err     error
}

func (f *fakeTags) Create(_ context.Context, _ vo.TenantID, t taxonomy.Tag) (taxonomy.Tag, error) {
	if f.err != nil {
		return taxonomy.Tag{}, f.err
	}
	f.created = append(f.created, t)
	return t, nil
}

func TestBootstrapCreatesDefaults(t *testing.T) {
	uow, types, ents, tags := &fakeUoW{}, &fakeTypes{}, &fakeEntities{}, &fakeTags{}
	tenant := vo.MustTenantID(vo.NewID())
	uc := usecases.NewGroupBootstrap(uow, types, ents, tags, true)

	err := uc.Bootstrap(context.Background(), tenant)

	if err != nil {
		t.Fatal(err)
	}
	if uow.calls != 1 {
		t.Fatal("bootstrap must run in a single transaction")
	}
	if len(types.created) != 2 || len(ents.created) != 8 || len(tags.created) != 6 {
		t.Fatalf("types=%d locations=%d tags=%d", len(types.created), len(ents.created), len(tags.created))
	}
	locationType := types.created[1]
	for i, e := range ents.created {
		if e.TypeID != locationType.ID || e.GroupID != tenant || e.AssetID != vo.AssetID(i+1) {
			t.Fatalf("location %d: %+v", i, e)
		}
	}
}

func TestBootstrapWithoutAssetIDs(t *testing.T) {
	ents := &fakeEntities{}
	uc := usecases.NewGroupBootstrap(&fakeUoW{}, &fakeTypes{}, ents, &fakeTags{}, false)

	if err := uc.Bootstrap(context.Background(), vo.MustTenantID(vo.NewID())); err != nil {
		t.Fatal(err)
	}
	for _, e := range ents.created {
		if !e.AssetID.IsZero() {
			t.Fatal("asset IDs must stay unassigned")
		}
	}
}

func TestBootstrapPropagatesErrors(t *testing.T) {
	uc := usecases.NewGroupBootstrap(&fakeUoW{}, &fakeTypes{}, &fakeEntities{failAt: 3}, &fakeTags{}, true)

	err := uc.Bootstrap(context.Background(), vo.MustTenantID(vo.NewID()))

	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected the repository error, got %v", err)
	}
}

func TestBootstrapRejectsZeroTenant(t *testing.T) {
	uc := usecases.NewGroupBootstrap(&fakeUoW{}, &fakeTypes{}, &fakeEntities{}, &fakeTags{}, true)

	if err := uc.Bootstrap(context.Background(), vo.TenantID{}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestBootstrapPropagatesTypeAndTagErrors(t *testing.T) {
	tenant := vo.MustTenantID(vo.NewID())
	typeErr := usecases.NewGroupBootstrap(&fakeUoW{}, &fakeTypes{err: domain.ErrConflict}, &fakeEntities{}, &fakeTags{}, true).
		Bootstrap(context.Background(), tenant)
	tagErr := usecases.NewGroupBootstrap(&fakeUoW{}, &fakeTypes{}, &fakeEntities{}, &fakeTags{err: domain.ErrConflict}, true).
		Bootstrap(context.Background(), tenant)

	if !errors.Is(typeErr, domain.ErrConflict) || !errors.Is(tagErr, domain.ErrConflict) {
		t.Fatalf("type=%v tag=%v", typeErr, tagErr)
	}
}
