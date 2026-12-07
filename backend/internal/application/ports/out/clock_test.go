package out_test

import (
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

func TestSystemClockIsUTC(t *testing.T) {
	var c out.Clock = out.SystemClock{}

	got := c.Now()

	if got.Location() != time.UTC || time.Since(got) > time.Minute {
		t.Fatalf("unexpected clock value %v", got)
	}
}
