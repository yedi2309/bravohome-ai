package maintenance_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

var today = vo.NewDateOnly(2026, 12, 7)

func scheduled() maintenance.Entry {
	return maintenance.Entry{EntityID: vo.NewID(), Name: "Cambiar filtro", ScheduledDate: today}
}

func TestEntryLifecycle(t *testing.T) {
	e := scheduled()
	if err := e.Validate(); err != nil || e.Status() != maintenance.StatusScheduled {
		t.Fatal("scheduled entry")
	}
	if !e.DueOn(today) || e.DueOn(today.AddDays(1)) {
		t.Fatal("due only on its scheduled day")
	}

	err := e.Complete(today)

	if err != nil || e.Status() != maintenance.StatusCompleted || e.DueOn(today) {
		t.Fatal("completed entries are not due")
	}
	if !errors.Is(e.Complete(today), domain.ErrConflict) {
		t.Fatal("cannot complete twice")
	}
	fresh := scheduled()
	if fresh.Complete(vo.DateOnly{}) == nil {
		t.Fatal("completion needs a date")
	}
}

func TestEntryCreatedCompleted(t *testing.T) {
	e := maintenance.Entry{EntityID: vo.NewID(), Name: "Revisión", Date: today, Cost: 30}
	if err := e.Validate(); err != nil || e.Status() != maintenance.StatusCompleted {
		t.Fatal("entry created as completed")
	}
}

func TestEntryValidate(t *testing.T) {
	cases := map[string]maintenance.Entry{
		"no entity":     {Name: "x", Date: today},
		"no name":       {EntityID: vo.NewID(), Date: today},
		"long name":     {EntityID: vo.NewID(), Name: strings.Repeat("x", 256), Date: today},
		"negative cost": {EntityID: vo.NewID(), Name: "x", Date: today, Cost: -1},
		"no dates":      {EntityID: vo.NewID(), Name: "x"},
	}
	for name, e := range cases {
		if e.Validate() == nil {
			t.Errorf("%s must fail", name)
		}
	}
}

func TestStatusFilter(t *testing.T) {
	sched, done := scheduled(), scheduled()
	_ = done.Complete(today)
	for _, s := range []string{"", "both", "scheduled", "completed"} {
		if _, err := maintenance.ParseStatusFilter(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	if _, err := maintenance.ParseStatusFilter("pending"); err == nil {
		t.Fatal("unknown filter")
	}
	if !sched.Matches(maintenance.FilterScheduled) || sched.Matches(maintenance.FilterCompleted) {
		t.Fatal("scheduled filter")
	}
	if !done.Matches(maintenance.FilterCompleted) || !done.Matches(maintenance.FilterBoth) {
		t.Fatal("completed filter")
	}
}

func TestNotifier(t *testing.T) {
	n := maintenance.Notifier{
		GroupID: vo.MustTenantID(vo.NewID()), UserID: vo.NewID(),
		Name: "Discord", URL: "discord://token@channel", IsActive: true,
	}
	if err := n.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := n.RedactedURL(); got != "discord://***" || strings.Contains(got, "token") {
		t.Fatalf("redacted URL leaks credentials: %q", got)
	}
	n.URL = "not a url"
	if n.Validate() == nil || n.RedactedURL() != "***" {
		t.Fatal("URL without scheme")
	}
	if (&maintenance.Notifier{}).Validate() == nil {
		t.Fatal("empty notifier")
	}
}
