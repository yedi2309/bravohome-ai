package pubsub

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"text/template"
	"time"

	gcpubsub "gocloud.dev/pubsub"
	_ "gocloud.dev/pubsub/awssnssqs"  // registra awssqs:// (Fase 9, ADR-018)
	_ "gocloud.dev/pubsub/mempubsub"  // registra mem://
	_ "gocloud.dev/pubsub/natspubsub" // registra nats:// (NATS_SERVER_URL)

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// memAckDeadline evita que mempubsub vuelva a entregar un trabajo largo
// (backup de una colección grande) mientras aún se procesa.
const memAckDeadline = "2h"

// GoCloudQueue implementa out.JobQueue y la recepción de mensajes de los
// workers sobre gocloud.dev/pubsub. BRAVOHOME_DATABASE_PUB_SUB_CONN_STRING es
// una plantilla con {{ .Topic }} (por defecto mem://{{ .Topic }}).
type GoCloudQueue struct {
	mu     sync.Mutex
	topics map[string]*gcpubsub.Topic
	subs   map[string]*gcpubsub.Subscription
}

var _ out.JobQueue = (*GoCloudQueue)(nil)

// OpenQueue abre un tema y una suscripción por cola. Se abren todas al
// arrancar: con mem:// un mensaje enviado antes de existir la suscripción
// se perdería.
func OpenQueue(ctx context.Context, connTemplate string, queues ...string) (*GoCloudQueue, error) {
	tmpl, err := template.New("pubsub").Option("missingkey=error").Parse(connTemplate)
	if err != nil {
		return nil, fmt.Errorf("pubsub: invalid connection template: %w", err)
	}
	q := &GoCloudQueue{topics: map[string]*gcpubsub.Topic{}, subs: map[string]*gcpubsub.Subscription{}}
	for _, name := range queues {
		var b strings.Builder
		if err := tmpl.Execute(&b, struct{ Topic string }{Topic: name}); err != nil {
			return nil, fmt.Errorf("pubsub: render connection string: %w", err)
		}
		topic, err := gcpubsub.OpenTopic(ctx, b.String())
		if err != nil {
			q.Close() //nolint:contextcheck // limpieza de un arranque fallido, con su propio timeout
			return nil, fmt.Errorf("pubsub: open topic %s: %w", name, err)
		}
		q.topics[name] = topic
		sub, err := gcpubsub.OpenSubscription(ctx, subscriptionURL(b.String()))
		if err != nil {
			q.Close() //nolint:contextcheck // limpieza de un arranque fallido, con su propio timeout
			return nil, fmt.Errorf("pubsub: open subscription %s: %w", name, err)
		}
		q.subs[name] = sub
	}
	return q, nil
}

// natsQueueGroup reparte cada trabajo entre las réplicas de BravoHome: con
// una suscripción NATS normal todas recibirían todos los mensajes.
const natsQueueGroup = "bravohome-workers"

// subscriptionURL deriva la URL de suscripción de la del tema:
//   - mem://   añade ackdeadline (trabajos largos);
//   - nats://  añade el grupo de cola natsQueueGroup;
//   - awssqs:// es la misma cola para enviar y recibir.
func subscriptionURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	qs := u.Query()
	switch u.Scheme {
	case "mem":
		if qs.Get("ackdeadline") == "" {
			qs.Set("ackdeadline", memAckDeadline)
		}
	case "nats":
		if qs.Get("queue") == "" {
			qs.Set("queue", natsQueueGroup)
		}
	default:
		return raw
	}
	u.RawQuery = qs.Encode()
	return u.String()
}

// errUnknownQueue indica una cola no abierta.
var errUnknownQueue = errors.New("pubsub: unknown queue")

// Enqueue publica payload en la cola.
func (q *GoCloudQueue) Enqueue(ctx context.Context, queue string, payload []byte) error {
	q.mu.Lock()
	t := q.topics[queue]
	q.mu.Unlock()
	if t == nil {
		return errUnknownQueue
	}
	return t.Send(ctx, &gcpubsub.Message{Body: payload})
}

// Receive bloquea hasta recibir un mensaje de queue o hasta que ctx acabe.
// ack confirma el mensaje.
func (q *GoCloudQueue) Receive(ctx context.Context, queue string) (body []byte, ack func(), err error) {
	q.mu.Lock()
	s := q.subs[queue]
	q.mu.Unlock()
	if s == nil {
		return nil, nil, errUnknownQueue
	}
	m, err := s.Receive(ctx)
	if err != nil {
		return nil, nil, err
	}
	return m.Body, m.Ack, nil
}

// closeTimeout acota el vaciado de temas y suscripciones al cerrar.
const closeTimeout = 5 * time.Second

// Close cierra suscripciones y temas.
func (q *GoCloudQueue) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	defer cancel()
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, s := range q.subs {
		_ = s.Shutdown(ctx)
	}
	for _, t := range q.topics {
		_ = t.Shutdown(ctx)
	}
	q.subs, q.topics = map[string]*gcpubsub.Subscription{}, map[string]*gcpubsub.Topic{}
}
