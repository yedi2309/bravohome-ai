package ai

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
)

func img(src string) *dto.AIImage { return &dto.AIImage{Source: src} }

func TestFirstInOrderPrefersEarlierCandidates(t *testing.T) {
	// Arrange: the first candidate is slower than the second, but wins.
	tasks := []func() *dto.AIImage{
		func() *dto.AIImage { time.Sleep(30 * time.Millisecond); return img("first") },
		func() *dto.AIImage { return img("second") },
	}

	// Act
	got := firstInOrder(context.Background(), tasks, 4)

	// Assert
	if got == nil || got.Source != "first" {
		t.Fatalf("got %+v, want the first candidate", got)
	}
}

func TestFirstInOrderDoesNotWaitForLaterCandidates(t *testing.T) {
	// Arrange: the first works quickly; the second would take a second.
	tasks := []func() *dto.AIImage{
		func() *dto.AIImage { return img("fast") },
		func() *dto.AIImage { time.Sleep(time.Second); return img("slow") },
	}

	// Act
	start := time.Now()
	got := firstInOrder(context.Background(), tasks, 4)

	// Assert
	if got == nil || got.Source != "fast" || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("got %+v after %v", got, time.Since(start))
	}
}

func TestFirstInOrderSkipsFailuresAndRunsInParallel(t *testing.T) {
	// Arrange: three failures of 100 ms each, then a success.
	var running, peak atomic.Int32
	slowFail := func() *dto.AIImage {
		n := running.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
		running.Add(-1)
		return nil
	}
	tasks := []func() *dto.AIImage{slowFail, slowFail, slowFail, func() *dto.AIImage { return img("last") }}

	// Act
	start := time.Now()
	got := firstInOrder(context.Background(), tasks, 4)

	// Assert
	if got == nil || got.Source != "last" {
		t.Fatalf("got %+v, want the only success", got)
	}
	if peak.Load() < 2 || time.Since(start) > 250*time.Millisecond {
		t.Fatalf("candidates must run in parallel: peak %d, took %v", peak.Load(), time.Since(start))
	}
}

func TestFirstInOrderReturnsBestSoFarOnDeadline(t *testing.T) {
	// Arrange: the preferred candidate never finishes in time.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	tasks := []func() *dto.AIImage{
		func() *dto.AIImage { time.Sleep(time.Second); return img("late") },
		func() *dto.AIImage { return img("ready") },
	}

	// Act
	got := firstInOrder(ctx, tasks, 4)

	// Assert
	if got == nil || got.Source != "ready" {
		t.Fatalf("got %+v, want the candidate that finished", got)
	}
	if firstInOrder(context.Background(), nil, 4) != nil {
		t.Fatal("no candidates must give no image")
	}
}
