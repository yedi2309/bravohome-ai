//go:build cloud

package pubsub_test

// Prueba contra un servidor NATS real (servicio de CI o nats-server local):
//
//	NATS_SERVER_URL=nats://127.0.0.1:4222 go test -tags cloud ./internal/adapters/outbound/pubsub/

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/pubsub"
)

func TestNATSQueueRoundTrip(t *testing.T) {
	if os.Getenv("NATS_SERVER_URL") == "" {
		t.Skip("NATS_SERVER_URL no definida")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	prefix := fmt.Sprintf("bhtest%d", time.Now().UnixNano())
	q, err := pubsub.OpenQueue(ctx, "nats://"+prefix+".{{ .Topic }}", "thumbnails", "collection_export")
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	for i := range 3 {
		if err := q.Enqueue(ctx, "thumbnails", fmt.Appendf(nil, `{"n":%d}`, i)); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	for range 3 {
		body, ack, err := q.Receive(ctx, "thumbnails")
		if err != nil {
			t.Fatal(err)
		}
		ack()
		seen[string(body)] = true
	}
	if len(seen) != 3 {
		t.Fatalf("received %v", seen)
	}
	// Una segunda réplica en el mismo grupo de cola reparte, no duplica.
	q2, err := pubsub.OpenQueue(ctx, "nats://"+prefix+".{{ .Topic }}", "collection_export")
	if err != nil {
		t.Fatal(err)
	}
	defer q2.Close()
	if err := q.Enqueue(ctx, "collection_export", []byte("once")); err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 2)
	for _, r := range []*pubsub.GoCloudQueue{q, q2} {
		go func() {
			body, ack, err := r.Receive(ctx, "collection_export")
			if err == nil {
				ack()
				got <- string(body)
			}
		}()
	}
	if b := <-got; b != "once" {
		t.Fatalf("body %q", b)
	}
	select {
	case b := <-got:
		t.Fatalf("message delivered twice: %q", b)
	case <-time.After(1500 * time.Millisecond):
	}
}
