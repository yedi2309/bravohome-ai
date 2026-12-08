package worker_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/worker"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func TestNextRun(t *testing.T) {
	loc := time.FixedZone("CET", 3600)
	now := time.Date(2026, 3, 1, 7, 59, 30, 0, loc)
	if got := worker.NextRun(worker.Task{OnTheHour: true}, now); !got.Equal(time.Date(2026, 3, 1, 8, 0, 0, 0, loc)) {
		t.Fatalf("on the hour: %v", got)
	}
	late := time.Date(2026, 3, 1, 23, 10, 0, 0, loc)
	if got := worker.NextRun(worker.Task{OnTheHour: true}, late); !got.Equal(time.Date(2026, 3, 2, 0, 0, 0, 0, loc)) {
		t.Fatalf("day rollover: %v", got)
	}
	if got := worker.NextRun(worker.Task{Every: 24 * time.Hour}, now); got.Sub(now) != 24*time.Hour {
		t.Fatal("interval")
	}
}

func TestSchedulerRunsAtStartAndStops(t *testing.T) {
	var runs atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	s := worker.NewScheduler(zerolog.Nop(), nil,
		worker.Task{Name: "purge", Every: time.Hour, AtStart: true, Run: func(context.Context, time.Time) (int, error) {
			runs.Add(1)
			return 1, nil
		}},
		worker.Task{Name: "boom", Every: time.Hour, AtStart: true, Run: func(context.Context, time.Time) (int, error) {
			panic("task panics are recovered")
		}},
	)
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	deadline := time.After(2 * time.Second)
	for runs.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("task did not run at start")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not stop")
	}
}

// fakeQueue entrega mensajes de un canal.
type fakeQueue struct {
	msgs  chan [2]string
	acked atomic.Int32
}

func (f *fakeQueue) Receive(ctx context.Context, queue string) ([]byte, func(), error) {
	for {
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case m := <-f.msgs:
			if m[0] != queue {
				f.msgs <- m
				time.Sleep(time.Millisecond)
				continue
			}
			return []byte(m[1]), func() { f.acked.Add(1) }, nil
		}
	}
}

type runner struct {
	mu     sync.Mutex
	thumbs []dto.ThumbnailJob
	export []dto.TransferJob
}

func (r *runner) GenerateThumbnail(_ context.Context, j dto.ThumbnailJob) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.thumbs = append(r.thumbs, j)
	return errors.New("decode failed") // un error no impide confirmar
}

func (r *runner) RunExport(_ context.Context, j dto.TransferJob) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.export = append(r.export, j)
	return nil
}

func (r *runner) RunImport(context.Context, dto.TransferJob) error { panic("recovered") }

func TestConsumersDispatchAndAck(t *testing.T) {
	q := &fakeQueue{msgs: make(chan [2]string, 10)}
	id := vo.NewID()
	q.msgs <- [2]string{out.QueueThumbnails, `{"Tenant":"` + id.String() + `","EntityID":"` + id.String() + `","AttachmentID":"` + id.String() + `"}`}
	q.msgs <- [2]string{out.QueueCollectionExport, `{"Tenant":"` + id.String() + `","JobID":"` + id.String() + `","Actor":"` + id.String() + `"}`}
	q.msgs <- [2]string{out.QueueCollectionImport, `{"Tenant":"` + id.String() + `","JobID":"` + id.String() + `","Actor":"` + id.String() + `"}`}
	q.msgs <- [2]string{out.QueueThumbnails, `{"Unknown":1}`}
	r := &runner{}
	ctx, cancel := context.WithCancel(context.Background())
	c := worker.NewConsumers(q, r, zerolog.Nop())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	deadline := time.After(3 * time.Second)
	for q.acked.Load() < 4 {
		select {
		case <-deadline:
			t.Fatalf("acked %d of 4", q.acked.Load())
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	<-done
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.thumbs) != 1 || r.thumbs[0].AttachmentID != id || len(r.export) != 1 {
		t.Fatalf("dispatch: %+v %+v", r.thumbs, r.export)
	}
}
