package mid

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func serve(h http.Handler, ip, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, nil)
	r.RemoteAddr = ip + ":1234"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestFailureLimiterResetsOnSuccessAndIsolatesKeys(t *testing.T) {
	clk := &fakeClock{t: time.Unix(0, 0)}
	status := http.StatusUnauthorized
	l := NewFailureLimiter(FailureLimiterConfig{Enabled: true, Window: time.Minute, MaxAttempts: 3, BaseBackoff: 10 * time.Second, MaxBackoff: 30 * time.Second, Now: clk.now})
	h := l.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))

	serve(h, "1.1.1.1", "/login")
	serve(h, "1.1.1.1", "/login")
	status = http.StatusOK
	serve(h, "1.1.1.1", "/login") // éxito: reinicia
	status = http.StatusUnauthorized
	serve(h, "1.1.1.1", "/login")
	serve(h, "1.1.1.1", "/login")
	if w := serve(h, "1.1.1.1", "/login"); w.Code != http.StatusUnauthorized {
		t.Fatalf("third failure after reset should still pass through, got %d", w.Code)
	}
	if w := serve(h, "1.1.1.1", "/login"); w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", w.Code)
	}
	if w := serve(h, "2.2.2.2", "/login"); w.Code != http.StatusUnauthorized {
		t.Fatalf("another IP must not be blocked, got %d", w.Code)
	}
	// Ventana: fallos separados más de Window no se acumulan.
	clk.t = clk.t.Add(time.Hour)
	for range 2 {
		serve(h, "3.3.3.3", "/login")
		clk.t = clk.t.Add(2 * time.Minute)
	}
	if w := serve(h, "3.3.3.3", "/login"); w.Code != http.StatusUnauthorized {
		t.Fatalf("old failures must expire, got %d", w.Code)
	}
}

func TestFailureLimiterBackoffIsCapped(t *testing.T) {
	clk := &fakeClock{t: time.Unix(0, 0)}
	l := NewFailureLimiter(FailureLimiterConfig{Enabled: true, Window: time.Minute, MaxAttempts: 1, BaseBackoff: 10 * time.Second, MaxBackoff: 25 * time.Second, Now: clk.now})
	h := l.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))

	var last string
	for range 4 {
		serve(h, "1.1.1.1", "/login")
		w := serve(h, "1.1.1.1", "/login")
		last = w.Header().Get("Retry-After")
		clk.t = clk.t.Add(time.Minute)
	}
	if last != "25" {
		t.Fatalf("backoff must be capped at 25s, got %s", last)
	}
}

func TestRateLimiterWindow(t *testing.T) {
	clk := &fakeClock{t: time.Unix(0, 0)}
	h := NewRateLimiter(2, time.Minute, clk.now).Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))

	a, b, c := serve(h, "1.1.1.1", "/r"), serve(h, "1.1.1.1", "/r"), serve(h, "1.1.1.1", "/r")
	clk.t = clk.t.Add(time.Minute)
	d := serve(h, "1.1.1.1", "/r")

	if a.Code != 200 || b.Code != 200 || c.Code != http.StatusTooManyRequests || d.Code != 200 {
		t.Fatalf("codes %d %d %d %d", a.Code, b.Code, c.Code, d.Code)
	}
	if c.Header().Get("Retry-After") != "60" {
		t.Fatalf("Retry-After = %q", c.Header().Get("Retry-After"))
	}
}

func TestClientInfoTrustsProxyOnlyWhenConfigured(t *testing.T) {
	var got string
	var https bool
	capture := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got, https = ClientIP(r), IsHTTPS(r) })
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.2:5555"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.9")
	r.Header.Set("X-Forwarded-Proto", "https")

	ClientInfo(false)(capture).ServeHTTP(httptest.NewRecorder(), r)
	if got != "10.0.0.2" || https {
		t.Fatalf("untrusted proxy: ip=%s https=%v", got, https)
	}
	ClientInfo(true)(capture).ServeHTTP(httptest.NewRecorder(), r)
	if got != "203.0.113.9" || !https {
		t.Fatalf("trusted proxy must use the rightmost XFF entry: ip=%s https=%v", got, https)
	}
}
