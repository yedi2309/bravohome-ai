// Package worker contiene los adaptadores de entrada asíncronos: los
// consumidores de las colas PubSub (thumbnails, collection_export,
// collection_import) y el scheduler de tareas recurrentes. Solo dependen de
// los puertos de entrada.
package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Receiver entrega mensajes de una cola. ack confirma el mensaje.
type Receiver interface {
	Receive(ctx context.Context, queue string) (body []byte, ack func(), err error)
}

// Queue describe un consumidor.
type Queue struct {
	Name    string
	Workers int
	Timeout time.Duration
	handle  func(ctx context.Context, body []byte) error
}

// Consumers procesa las colas de trabajos con un número fijo de goroutines
// por cola.
type Consumers struct {
	recv   Receiver
	log    zerolog.Logger
	queues []Queue
	// retryDelay es la espera tras un error de recepción.
	retryDelay time.Duration
}

// maxPayload acota el tamaño de un mensaje.
const maxPayload = 64 << 10

// decode lee un mensaje JSON estricto.
func decode[T any](body []byte) (T, error) {
	var v T
	if len(body) > maxPayload {
		return v, errors.New("worker: payload too large")
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	err := dec.Decode(&v)
	return v, err
}

// NewConsumers crea los consumidores de las tres colas.
func NewConsumers(recv Receiver, jobs in.JobRunner, log zerolog.Logger) *Consumers {
	return &Consumers{
		recv: recv, log: log, retryDelay: time.Second,
		queues: []Queue{
			{Name: out.QueueThumbnails, Workers: 2, Timeout: 2 * time.Minute, handle: func(ctx context.Context, b []byte) error {
				job, err := decode[dto.ThumbnailJob](b)
				if err != nil {
					return err
				}
				return jobs.GenerateThumbnail(ctx, job)
			}},
			{Name: out.QueueCollectionExport, Workers: 1, Timeout: 2 * time.Hour, handle: func(ctx context.Context, b []byte) error {
				job, err := decode[dto.TransferJob](b)
				if err != nil {
					return err
				}
				return jobs.RunExport(ctx, job)
			}},
			{Name: out.QueueCollectionImport, Workers: 1, Timeout: 2 * time.Hour, handle: func(ctx context.Context, b []byte) error {
				job, err := decode[dto.TransferJob](b)
				if err != nil {
					return err
				}
				return jobs.RunImport(ctx, job)
			}},
		},
	}
}

// Run consume hasta que ctx termina y espera a los trabajos en curso.
func (c *Consumers) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, q := range c.queues {
		for range max(q.Workers, 1) {
			wg.Go(func() { c.loop(ctx, q) })
		}
	}
	wg.Wait()
}

func (c *Consumers) loop(ctx context.Context, q Queue) {
	log := c.log.With().Str("queue", q.Name).Logger()
	for {
		body, ack, err := c.recv.Receive(ctx, q.Name)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Error().Err(err).Msg("receive failed")
			select {
			case <-ctx.Done():
				return
			case <-time.After(c.retryDelay):
			}
			continue
		}
		start := time.Now()
		if err := c.process(ctx, q, body); err != nil {
			log.Error().Err(err).Dur("took", time.Since(start)).Msg("job failed")
		} else {
			log.Debug().Dur("took", time.Since(start)).Msg("job done")
		}
		// Siempre se confirma: el estado del trabajo ya refleja el fallo y
		// reintentar un mensaje inválido solo repetiría el error.
		ack()
	}
}

// process ejecuta el manejador con timeout y recupera pánicos.
func (c *Consumers) process(ctx context.Context, q Queue, body []byte) (err error) {
	ctx, cancel := context.WithTimeout(ctx, q.Timeout) // al apagar se cancela y el trabajo queda failed
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("worker: panic: %v", r)
		}
	}()
	return q.handle(ctx, body)
}
