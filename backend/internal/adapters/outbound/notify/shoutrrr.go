// Package notify implementa el envío de notificaciones: Shoutrrr con la
// guardia SSRF (InstallNotifierRedirectGuard) y el mailer SMTP.
package notify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"time"

	"github.com/nicholas-fedor/shoutrrr/pkg/router"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/security"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// DefaultTimeout acota cada envío.
const DefaultTimeout = 15 * time.Second

// ShoutrrrSender implementa out.NotificationSender. Cada envío crea un
// router de Shoutrrr con:
//
//   - un cliente HTTP con publicOnlyDialer y RedirectGuard (servicios HTTP);
//   - el mismo dialer para servicios TCP (SMTP, XMPP, MQTT).
//
// La IP se comprueba en el momento de conectar, tras resolver DNS, así que un
// rebinding no esquiva la política. Un servicio que no admita ninguna de las
// dos inyecciones se rechaza (fail closed).
type ShoutrrrSender struct {
	guard   *security.Guard
	timeout time.Duration
	logger  types.StdLogger
}

var _ out.NotificationSender = (*ShoutrrrSender)(nil)

// NewShoutrrrSender crea el emisor con la política de BRAVOHOME_NOTIFIER_*.
func NewShoutrrrSender(policy security.NetPolicy, audit out.SecurityAuditLogger, timeout time.Duration) *ShoutrrrSender {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &ShoutrrrSender{
		guard:   security.NewGuard("notifier", policy, audit),
		timeout: timeout,
		logger:  log.New(io.Discard, "", 0), // los logs de Shoutrrr pueden incluir URLs con credenciales
	}
}

// ErrSendFailed es el error público de un envío fallido. No incluye la URL,
// que suele contener tokens del servicio de destino.
var ErrSendFailed = errors.New("notify: message could not be delivered")

// ErrServiceNotGuarded indica un servicio sin punto de inyección de red.
var ErrServiceNotGuarded = errors.New("notify: service does not support egress control")

// Send entrega message a la URL Shoutrrr indicada.
func (s *ShoutrrrSender) Send(ctx context.Context, rawURL, message string) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" {
		return domain.NewValidation("url", "must be a Shoutrrr URL (service://...)")
	}
	opts := types.SenderOptions{
		// La guardia comprueba la IP en Dialer.Control, que no recibe contexto;
		// las conexiones sí usan el ctx del envío.
		HTTPClient:  s.guard.HTTPClient(s.timeout),         //nolint:contextcheck // ver comentario
		DialContext: s.guard.Dialer(s.timeout).DialContext, //nolint:contextcheck // ver comentario
		Timeout:     s.timeout,
	}
	r, err := router.NewWithOptions(s.logger, opts, rawURL)
	if err != nil {
		return domain.NewValidation("url", "is not a supported Shoutrrr URL")
	}
	defer func() { _ = r.Close() }()
	svc, err := r.Locate(rawURL)
	if err != nil {
		return domain.NewValidation("url", "is not a supported Shoutrrr URL")
	}
	_, httpOK := svc.(types.HTTPClientSetter)
	_, dialOK := svc.(types.DialContextSetter)
	if !httpOK && !dialOK && u.Scheme != "logger" {
		return fmt.Errorf("%w: %s", ErrServiceNotGuarded, u.Scheme)
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	for _, err := range r.SendContext(ctx, message, nil) {
		if err == nil {
			continue
		}
		if errors.Is(err, security.ErrSSRFBlocked) {
			return fmt.Errorf("%w: %w", ErrSendFailed, security.ErrSSRFBlocked)
		}
		return fmt.Errorf("%w via %s", ErrSendFailed, u.Scheme)
	}
	return nil
}
