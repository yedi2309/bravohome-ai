package pubsub_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/pubsub"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

var tenant = vo.MustTenantID(vo.NewID())

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestPublishDeliversToTopicSubscribersOnly(t *testing.T) {
	// Arrange
	bus := pubsub.NewEventBus(zerolog.Nop())
	defer bus.Close()
	var entity, tags atomic.Int32
	bus.Subscribe(out.TopicEntityMutation, func(e out.Event) {
		if e.Tenant == tenant {
			entity.Add(1)
		}
	})
	bus.Subscribe(out.TopicTagMutation, func(out.Event) { tags.Add(1) })

	// Act
	bus.Publish(out.Event{Topic: out.TopicEntityMutation, Tenant: tenant})
	bus.Publish(out.Event{Topic: out.TopicEntityMutation, Tenant: tenant})

	// Assert
	waitFor(t, func() bool { return entity.Load() == 2 })
	if tags.Load() != 0 {
		t.Fatal("tag subscriber must not receive entity events")
	}
}

func TestUnsubscribeStopsDelivery(t *testing.T) {
	bus := pubsub.NewEventBus(zerolog.Nop())
	defer bus.Close()
	var n atomic.Int32
	unsub := bus.Subscribe(out.TopicGroupMutation, func(out.Event) { n.Add(1) })
	bus.Publish(out.Event{Topic: out.TopicGroupMutation, Tenant: tenant})
	waitFor(t, func() bool { return n.Load() == 1 })

	unsub()
	bus.Publish(out.Event{Topic: out.TopicGroupMutation, Tenant: tenant})
	bus.Close() // vacía el canal antes de comprobar

	if n.Load() != 1 {
		t.Fatalf("expected 1 delivery, got %d", n.Load())
	}
}

func TestPublishNeverBlocksAndDropsWhenFull(t *testing.T) {
	// Arrange: un suscriptor bloqueado llena el buffer de 100.
	bus := pubsub.NewEventBus(zerolog.Nop())
	release := make(chan struct{})
	var once sync.Once
	bus.Subscribe(out.TopicEntityMutation, func(out.Event) { <-release })
	defer func() { once.Do(func() { close(release) }); bus.Close() }()

	// Act
	done := make(chan struct{})
	go func() {
		for range pubsub.BufferSize + 50 {
			bus.Publish(out.Event{Topic: out.TopicEntityMutation, Tenant: tenant})
		}
		close(done)
	}()

	// Assert
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Publish blocked")
	}
	if bus.Dropped() == 0 {
		t.Fatal("expected dropped events when the buffer is full")
	}
}

func TestSubscriberPanicDoesNotStopBus(t *testing.T) {
	bus := pubsub.NewEventBus(zerolog.Nop())
	defer bus.Close()
	var ok atomic.Int32
	bus.Subscribe(out.TopicUserMutation, func(out.Event) { panic("boom") })
	bus.Subscribe(out.TopicUserMutation, func(out.Event) { ok.Add(1) })

	bus.Publish(out.Event{Topic: out.TopicUserMutation, Tenant: tenant})
	bus.Publish(out.Event{Topic: out.TopicUserMutation, Tenant: tenant})

	waitFor(t, func() bool { return ok.Load() == 2 })
}

func TestPublishIgnoresZeroTenantAndClosedBus(t *testing.T) {
	bus := pubsub.NewEventBus(zerolog.Nop())
	var n atomic.Int32
	bus.Subscribe(out.TopicEntityMutation, func(out.Event) { n.Add(1) })

	bus.Publish(out.Event{Topic: out.TopicEntityMutation})
	bus.Close()
	bus.Publish(out.Event{Topic: out.TopicEntityMutation, Tenant: tenant})
	bus.Close() // idempotente

	if n.Load() != 0 {
		t.Fatalf("expected no deliveries, got %d", n.Load())
	}
}
