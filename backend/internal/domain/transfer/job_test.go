package transfer_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

var (
	t0     = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	tenant = vo.MustTenantID(vo.NewID())
)

func TestExportHappyPath(t *testing.T) {
	j, err := transfer.NewJob(tenant, transfer.KindExport, t0)
	if err != nil || j.Status != transfer.StatusPending {
		t.Fatal(err)
	}

	steps := []error{
		j.Start(t0),
		j.Report(40, t0),
		j.Report(20, t0), // no retrocede
		j.Report(150, t0),
		j.Complete("g/exports/x.zip", 1024, t0),
	}

	for i, e := range steps {
		if e != nil {
			t.Fatalf("step %d: %v", i, e)
		}
	}
	if j.Status != transfer.StatusCompleted || j.Progress != 100 || !j.Downloadable() || !j.IsTerminal() {
		t.Fatalf("final state: %+v", j)
	}
}

func TestReportCapsBelow100WhileRunning(t *testing.T) {
	j, _ := transfer.NewJob(tenant, transfer.KindImport, t0)
	_ = j.Start(t0)
	_ = j.Report(500, t0)
	if j.Progress != 99 {
		t.Fatalf("progress = %d", j.Progress)
	}
	_ = j.Report(-5, t0)
	if j.Progress != 99 {
		t.Fatal("progress must not go back")
	}
}

func TestInvalidTransitions(t *testing.T) {
	j, _ := transfer.NewJob(tenant, transfer.KindExport, t0)

	if !errors.Is(j.Report(10, t0), domain.ErrConflict) || !errors.Is(j.Complete("p", 1, t0), domain.ErrConflict) {
		t.Fatal("pending job cannot report or complete")
	}
	_ = j.Start(t0)
	if !errors.Is(j.Start(t0), domain.ErrConflict) {
		t.Fatal("cannot start twice")
	}
	if j.Complete("", 0, t0) == nil {
		t.Fatal("export needs an artifact")
	}
	_ = j.Fail("disk full", t0)
	if !errors.Is(j.Fail("again", t0), domain.ErrConflict) || j.Downloadable() {
		t.Fatal("failed is terminal")
	}
}

func TestImportCompletesWithoutArtifact(t *testing.T) {
	j, _ := transfer.NewJob(tenant, transfer.KindImport, t0)
	_ = j.Start(t0)
	if err := j.Complete("", 0, t0); err != nil || j.Downloadable() {
		t.Fatal("imports complete without artifact and are not downloadable")
	}
}

func TestFailFromPendingAndTruncation(t *testing.T) {
	j, _ := transfer.NewJob(tenant, transfer.KindImport, t0)

	_ = j.Fail(strings.Repeat("é", 2000), t0)

	if j.Status != transfer.StatusFailed || len([]rune(j.Error)) != transfer.MaxErrorLength {
		t.Fatalf("status=%s len=%d", j.Status, len([]rune(j.Error)))
	}
}

func TestPurgeable(t *testing.T) {
	j, _ := transfer.NewJob(tenant, transfer.KindExport, t0)
	if j.Purgeable(t0.Add(30 * 24 * time.Hour)) {
		t.Fatal("pending jobs are never purged")
	}
	_ = j.Start(t0)
	_ = j.Complete("p", 1, t0)
	if j.Purgeable(t0.Add(6*24*time.Hour)) || !j.Purgeable(t0.Add(8*24*time.Hour)) {
		t.Fatal("retention of 7 days")
	}
}

func TestNewJobValidation(t *testing.T) {
	if _, err := transfer.NewJob(vo.TenantID{}, transfer.KindExport, t0); err == nil {
		t.Fatal("tenant required")
	}
	if _, err := transfer.NewJob(tenant, "sync", t0); err == nil {
		t.Fatal("unknown kind")
	}
}
