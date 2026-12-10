// Package ws implementa el hub WebSocket de GET /api/v1/ws/events con
// Melody. Difunde {"event":"<tema>"} a las sesiones de la colección del
// evento y {"event":"ping"} cada 10 segundos.
//
// Seguridad:
//   - la ruta se monta tras la cadena WS (userMW con token en query
//     permitido solo aquí), así que el actor ya está resuelto al conectar;
//   - el origen debe coincidir con el host (CSWSH); Melody lo desactiva por
//     defecto y aquí se restaura con SameOrigin;
//   - los mensajes entrantes se ignoran y su tamaño se limita a 512 bytes;
//   - un evento dirigido a un usuario (UserID) solo llega a sus sesiones.
package ws

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/olahol/melody"
	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/mid"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// PingInterval es la frecuencia del ping de aplicación.
const PingInterval = 10 * time.Second

const actorKey = "actor"

// Hub conecta el bus de eventos con las sesiones WebSocket.
type Hub struct {
	m     *melody.Melody
	log   zerolog.Logger
	unsub []func()

	stop     chan struct{}
	stopOnce sync.Once
	wg       sync.WaitGroup
}

// NewHub crea el hub, se suscribe a todos los temas del bus y arranca el
// ping periódico. interval <= 0 usa PingInterval.
func NewHub(bus out.EventPublisher, log zerolog.Logger, interval time.Duration) *Hub {
	if interval <= 0 {
		interval = PingInterval
	}
	m := melody.New()
	m.Config.MaxMessageSize = 512
	m.Config.PingPeriod = 30 * time.Second
	m.Config.PongWait = 40 * time.Second
	m.Upgrader.Subprotocols = []string{mid.WSProtocolAuth}
	// Melody acepta cualquier origen por defecto: se restaura la regla de
	// mismo origen para impedir Cross-Site WebSocket Hijacking con la cookie
	// de sesión.
	m.Upgrader.CheckOrigin = SameOrigin
	m.HandleMessage(func(*melody.Session, []byte) {}) // la conexión es solo de salida
	m.HandleError(func(s *melody.Session, err error) {
		log.Debug().Err(err).Msg("websocket session error")
	})
	h := &Hub{m: m, log: log, stop: make(chan struct{})}
	for _, t := range out.AllTopics {
		h.unsub = append(h.unsub, bus.Subscribe(t, h.broadcast))
	}
	h.wg.Add(1)
	go h.pinger(interval)
	return h
}

// ServeHTTP actualiza la conexión. Debe montarse tras la cadena WS.
//
//	@Summary		Eventos en tiempo real de la colección (WebSocket)
//	@Description	Upgrade a WebSocket. Mensajes {"event":"<tema>"} (entity.mutation, tag.mutation, user.mutation...) y {"event":"ping"} cada 10 s. Autenticación: cookie de sesión, subprotocolo "bh-auth, <token>" o ?access_token.
//	@Tags			Base
//	@Security		Bearer
//	@Param			tenant	query	string	false	"ID de la colección (alternativa a X-Tenant)"
//	@Success		101
//	@Failure		401	{object}	web.ErrorBody
//	@Router			/v1/ws/events [get]
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	actor, ok := web.ActorFrom(r.Context())
	if !ok {
		web.JSON(w, http.StatusUnauthorized, web.ErrorBody{Error: "unauthorized"})
		return
	}
	if err := h.m.HandleRequestWithKeys(w, r, map[string]any{actorKey: actor}); err != nil {
		h.log.Debug().Err(err).Msg("websocket upgrade failed")
	}
}

// SameOrigin acepta peticiones sin Origin (clientes no navegador, que no
// envían cookies de forma ambiental) o cuyo Origin coincide con el host
// público (el Host, o X-Forwarded-Host detrás de un proxy de confianza).
func SameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, mid.PublicHost(r))
}

// Sessions devuelve el número de sesiones abiertas.
func (h *Hub) Sessions() int { return h.m.Len() }

func message(topic string) []byte { return []byte(`{"event":"` + topic + `"}`) }

func (h *Hub) broadcast(e out.Event) {
	msg := message(string(e.Topic))
	_ = h.m.BroadcastFilter(msg, func(s *melody.Session) bool {
		v, ok := s.Get(actorKey)
		if !ok {
			return false
		}
		a, ok := v.(dto.Actor)
		if !ok || a.Tenant != e.Tenant {
			return false
		}
		return e.UserID == nil || *e.UserID == a.UserID
	})
}

func (h *Hub) pinger(interval time.Duration) {
	defer h.wg.Done()
	t := time.NewTicker(interval)
	defer t.Stop()
	ping := message("ping")
	for {
		select {
		case <-h.stop:
			return
		case <-t.C:
			_ = h.m.Broadcast(ping)
		}
	}
}

// Close anula las suscripciones y cierra todas las sesiones.
func (h *Hub) Close() error {
	var err error
	h.stopOnce.Do(func() {
		for _, u := range h.unsub {
			u()
		}
		close(h.stop)
		h.wg.Wait()
		err = h.m.Close()
	})
	return err
}
