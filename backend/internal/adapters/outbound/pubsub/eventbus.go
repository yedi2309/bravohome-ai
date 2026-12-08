// Package pubsub contiene el bus de eventos en proceso. Las colas de
// trabajos de los workers (thumbnails, collection_export/import) llegan en
// la Fase 5.
package pubsub

import (
	"sync"
	"sync/atomic"

	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// BufferSize es la capacidad del canal del bus (sección 4 de la
// especificación).
const BufferSize = 100

// EventBus implementa out.EventPublisher con un canal con buffer y un único
// despachador. Publish nunca bloquea al caso de uso: si el buffer está lleno
// el evento se descarta y se cuenta, porque los eventos solo provocan
// refrescos y reindexados que el siguiente evento vuelve a disparar.
type EventBus struct {
	ch      chan out.Event
	log     zerolog.Logger
	dropped atomic.Int64

	mu     sync.RWMutex
	nextID int
	subs   map[out.Topic]map[int]func(out.Event)

	closeOnce sync.Once
	done      chan struct{}
	closed    atomic.Bool
}

var _ out.EventPublisher = (*EventBus)(nil)

// NewEventBus crea el bus y arranca su despachador.
func NewEventBus(log zerolog.Logger) *EventBus {
	b := &EventBus{
		ch:   make(chan out.Event, BufferSize),
		log:  log,
		subs: make(map[out.Topic]map[int]func(out.Event)),
		done: make(chan struct{}),
	}
	go b.run()
	return b
}

// Publish encola el evento sin bloquear.
func (b *EventBus) Publish(e out.Event) {
	if b.closed.Load() || e.Tenant.IsZero() {
		return
	}
	defer func() { _ = recover() }() // carrera con Close: el canal puede cerrarse
	select {
	case b.ch <- e:
	default:
		if n := b.dropped.Add(1); n == 1 || n%100 == 0 {
			b.log.Warn().Str("topic", string(e.Topic)).Int64("dropped", n).Msg("event bus full, event dropped")
		}
	}
}

// Subscribe registra fn para topic. fn se ejecuta en la goroutine del
// despachador: debe ser rápida y no bloquear.
func (b *EventBus) Subscribe(topic out.Topic, fn func(out.Event)) func() {
	b.mu.Lock()
	defer b.mu.Unlock()
	id := b.nextID
	b.nextID++
	if b.subs[topic] == nil {
		b.subs[topic] = make(map[int]func(out.Event))
	}
	b.subs[topic][id] = fn
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.subs[topic], id)
	}
}

// Dropped devuelve los eventos descartados por buffer lleno.
func (b *EventBus) Dropped() int64 { return b.dropped.Load() }

// Close deja de aceptar eventos y espera a despachar los pendientes.
func (b *EventBus) Close() {
	b.closeOnce.Do(func() {
		b.closed.Store(true)
		close(b.ch)
		<-b.done
	})
}

func (b *EventBus) run() {
	defer close(b.done)
	for e := range b.ch {
		b.mu.RLock()
		fns := make([]func(out.Event), 0, len(b.subs[e.Topic]))
		for _, fn := range b.subs[e.Topic] {
			fns = append(fns, fn)
		}
		b.mu.RUnlock()
		for _, fn := range fns {
			b.dispatch(fn, e)
		}
	}
}

// dispatch aísla al bus del pánico de un suscriptor.
func (b *EventBus) dispatch(fn func(out.Event), e out.Event) {
	defer func() {
		if r := recover(); r != nil {
			b.log.Error().Interface("panic", r).Str("topic", string(e.Topic)).Msg("event subscriber panicked")
		}
	}()
	fn(e)
}
