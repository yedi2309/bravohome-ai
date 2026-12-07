package shared_test

import (
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/shared"
)

func TestNewPage(t *testing.T) {
	cases := []struct {
		number, size         int
		wantNumber, wantSize int
		wantOffset           int
	}{
		{0, 0, 1, shared.DefaultPageSize, 0},
		{3, 10, 3, 10, 20},
		{-1, 5000, 1, shared.MaxPageSize, 0},
	}
	for _, c := range cases {
		p := shared.NewPage(c.number, c.size)
		if p.Number != c.wantNumber || p.Size != c.wantSize || p.Offset() != c.wantOffset {
			t.Errorf("NewPage(%d,%d) = %+v offset %d", c.number, c.size, p, p.Offset())
		}
	}
}

func TestPageResult(t *testing.T) {
	r := shared.NewPageResult[string](nil, shared.NewPage(2, 10), 25)

	if r.Items == nil || len(r.Items) != 0 || r.Page != 2 || r.TotalPages() != 3 {
		t.Fatalf("unexpected result %+v", r)
	}
	if (shared.PageResult[int]{}).TotalPages() != 0 {
		t.Fatal("zero page size")
	}
}

func TestPtrDeref(t *testing.T) {
	p := shared.Ptr(5)
	if *p != 5 || shared.Deref(p) != 5 || shared.Deref[int](nil) != 0 {
		t.Fatal("Ptr/Deref")
	}
}
