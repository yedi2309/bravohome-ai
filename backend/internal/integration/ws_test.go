package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func (h *harness) dialWS(t *testing.T, query string, header http.Header) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	u := "ws" + strings.TrimPrefix(h.srv.URL, "http") + "/api/v1/ws/events" + query
	if header == nil {
		header = http.Header{}
	}
	header.Set("Origin", h.srv.URL)
	return websocket.DefaultDialer.Dial(u, header)
}

func readEvent(t *testing.T, c *websocket.Conn, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_ = c.SetReadDeadline(deadline)
		_, data, err := c.ReadMessage()
		if err != nil {
			t.Fatalf("waiting for %s: %v", want, err)
		}
		if string(data) == `{"event":"`+want+`"}` {
			return
		}
	}
	t.Fatalf("event %s not received", want)
}

func TestWebSocketReceivesCollectionEvents(t *testing.T) {
	// Arrange
	h := newHarness(t)
	ana, bob := h.newSession("ana@example.com"), h.newSession("bob@example.com")
	item, _ := h.types(ana)
	ca, res, err := h.dialWS(t, "?access_token="+ana.token, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = res.Body.Close()
	defer func() { _ = ca.Close() }()
	cb, res, err := h.dialWS(t, "", http.Header{"Sec-WebSocket-Protocol": []string{"bh-auth, " + bob.token}})
	if err != nil {
		t.Fatalf("dial with subprotocol: %v", err)
	}
	_ = res.Body.Close()
	defer func() { _ = cb.Close() }()

	// Act
	h.createEntity(ana, map[string]any{"name": "Router", "entityTypeId": item})

	// Assert: Ana recibe el evento y el ping; Bob (otra colección) no recibe el evento.
	readEvent(t, ca, "entity.mutation")
	readEvent(t, ca, "ping")
	_ = cb.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
	for {
		_, data, err := cb.ReadMessage()
		if err != nil {
			break
		}
		if string(data) != `{"event":"ping"}` {
			t.Fatalf("bob received another tenant's event: %s", data)
		}
	}
}

func TestWebSocketRejectsAPIKeyInQuery(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	var key struct {
		Token string `json:"token"`
	}
	h.call(s, http.MethodPost, "/api/v1/users/self/api-keys", map[string]any{"name": "ci"}, http.StatusCreated, &key)

	_, res, err := h.dialWS(t, "?access_token="+key.Token, nil)
	if err == nil || res == nil || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("API key in query must be rejected, got %v", res)
	}
	_ = res.Body.Close()
}
