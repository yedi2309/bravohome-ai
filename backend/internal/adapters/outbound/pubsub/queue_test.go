package pubsub_test

import (
	"context"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/pubsub"
)

func TestQueueRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	q, err := pubsub.OpenQueue(ctx, "mem://test-{{ .Topic }}", "thumbnails", "collection_export")
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if err := q.Enqueue(ctx, "thumbnails", []byte(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	body, ack, err := q.Receive(ctx, "thumbnails")
	if err != nil || string(body) != `{"a":1}` {
		t.Fatalf("receive: %q %v", body, err)
	}
	ack()
	if err := q.Enqueue(ctx, "unknown", nil); err == nil {
		t.Fatal("unknown queue")
	}
	if _, err := pubsub.OpenQueue(ctx, "mem://{{ .Missing }}", "x"); err == nil {
		t.Fatal("invalid template field")
	}
}
