package ws_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/ws"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// syncBus es un EventPublisher síncrono para tests (los adaptadores de
// entrada no pueden importar el bus real de adapters/outbound).
type syncBus struct {
	mu   sync.Mutex
	subs map[out.Topic][]func(out.Event)
}

func (b *syncBus) Publish(e out.Event) {
	b.mu.Lock()
	fns := append([]func(out.Event){}, b.subs[e.Topic]...)
	b.mu.Unlock()
	for _, fn := range fns {
		fn(e)
	}
}

func (b *syncBus) Subscribe(t out.Topic, fn func(out.Event)) func() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.subs == nil {
		b.subs = map[out.Topic][]func(out.Event){}
	}
	b.subs[t] = append(b.subs[t], fn)
	return func() {}
}

// fakeAuth simula la cadena WS: el actor llega en cabeceras de test.
func fakeAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tenant, err := vo.ParseTenantID(r.URL.Query().Get("tenant"))
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		user, _ := vo.ParseID(r.URL.Query().Get("user"))
		ctx := web.WithActor(r.Context(), dto.Actor{UserID: user, Tenant: tenant, Role: vo.RoleUser, TokenRole: vo.AuthRoleUser})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type fixture struct {
	srv *httptest.Server
	bus *syncBus
	hub *ws.Hub
}

func newFixture(t *testing.T, ping time.Duration) fixture {
	t.Helper()
	bus := &syncBus{}
	hub := ws.NewHub(bus, zerolog.Nop(), ping)
	srv := httptest.NewServer(fakeAuth(hub))
	t.Cleanup(func() { srv.Close(); _ = hub.Close() })
	return fixture{srv: srv, bus: bus, hub: hub}
}

func (f fixture) dial(t *testing.T, tenant vo.TenantID, user vo.ID) *websocket.Conn {
	t.Helper()
	u := "ws" + strings.TrimPrefix(f.srv.URL, "http") + "/?tenant=" + tenant.String() + "&user=" + user.String()
	h := http.Header{"Origin": []string{f.srv.URL}}
	c, res, err := websocket.DefaultDialer.Dial(u, h)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = res.Body.Close()
	t.Cleanup(func() { _ = c.Close() })
	deadline := time.Now().Add(2 * time.Second)
	for f.hub.Sessions() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	return c
}

func read(t *testing.T, c *websocket.Conn, wait time.Duration) (string, bool) {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(wait))
	_, data, err := c.ReadMessage()
	if err != nil {
		return "", false
	}
	var m struct {
		Event string `json:"event"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("invalid message %q", data)
	}
	return m.Event, true
}

func TestBroadcastOnlyToSameTenant(t *testing.T) {
	// Arrange
	f := newFixture(t, time.Hour)
	a, b := vo.MustTenantID(vo.NewID()), vo.MustTenantID(vo.NewID())
	ca := f.dial(t, a, vo.NewID())
	cb := f.dial(t, b, vo.NewID())

	// Act
	f.bus.Publish(out.Event{Topic: out.TopicEntityMutation, Tenant: a})

	// Assert
	if ev, ok := read(t, ca, 2*time.Second); !ok || ev != "entity.mutation" {
		t.Fatalf("tenant A expected entity.mutation, got %q %v", ev, ok)
	}
	if ev, ok := read(t, cb, 300*time.Millisecond); ok {
		t.Fatalf("tenant B must not receive A's events, got %q", ev)
	}
}

func TestUserScopedEventReachesOnlyThatUser(t *testing.T) {
	f := newFixture(t, time.Hour)
	tenant := vo.MustTenantID(vo.NewID())
	alice, bob := vo.NewID(), vo.NewID()
	ca := f.dial(t, tenant, alice)
	cb := f.dial(t, tenant, bob)

	f.bus.Publish(out.Event{Topic: out.TopicUserMutation, Tenant: tenant, UserID: &alice})

	if ev, ok := read(t, ca, 2*time.Second); !ok || ev != "user.mutation" {
		t.Fatalf("alice expected user.mutation, got %q", ev)
	}
	if ev, ok := read(t, cb, 300*time.Millisecond); ok {
		t.Fatalf("bob must not receive alice's preferences event, got %q", ev)
	}
}

func TestPingIsSentPeriodically(t *testing.T) {
	f := newFixture(t, 30*time.Millisecond)
	c := f.dial(t, vo.MustTenantID(vo.NewID()), vo.NewID())

	if ev, ok := read(t, c, 2*time.Second); !ok || ev != "ping" {
		t.Fatalf("expected ping, got %q", ev)
	}
}

func TestRejectsWithoutActorAndCrossOrigin(t *testing.T) {
	f := newFixture(t, time.Hour)
	base := "ws" + strings.TrimPrefix(f.srv.URL, "http")

	// Sin actor: 401 antes del upgrade.
	_, res, err := websocket.DefaultDialer.Dial(base+"/", nil)
	if err == nil || res == nil || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without actor, got %v", res)
	}
	_ = res.Body.Close()

	// Origen de otro sitio: rechazado (Cross-Site WebSocket Hijacking).
	u := base + "/?tenant=" + vo.NewID().String() + "&user=" + vo.NewID().String()
	_, res, err = websocket.DefaultDialer.Dial(u, http.Header{"Origin": []string{"https://evil.example"}})
	if err == nil || res == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin upgrade, got %v", res)
	}
	_ = res.Body.Close()
}

func TestSubprotocolIsEchoed(t *testing.T) {
	f := newFixture(t, time.Hour)
	d := websocket.Dialer{Subprotocols: []string{"bh-auth", "token-value"}}
	u := "ws" + strings.TrimPrefix(f.srv.URL, "http") + "/?tenant=" + vo.NewID().String() + "&user=" + vo.NewID().String()
	c, res, err := d.Dial(u, http.Header{"Origin": []string{f.srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_ = res.Body.Close()
	if c.Subprotocol() != "bh-auth" {
		t.Fatalf("server must select bh-auth, got %q", c.Subprotocol())
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	f := newFixture(t, time.Hour)
	_ = f.dial(t, vo.MustTenantID(vo.NewID()), vo.NewID())
	if err := f.hub.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.hub.Close(); err != nil {
		t.Fatal(err)
	}
}
