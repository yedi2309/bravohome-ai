package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/mid"
)

func TestStatusAndSecurityHeaders(t *testing.T) {
	h := newHarness(t)

	r := h.do(req{method: http.MethodGet, path: "/api/v1/status"})

	var s map[string]any
	r.json(t, &s)
	if r.status != http.StatusOK || s["title"] != "BravoHome" || s["allowRegistration"] != true {
		t.Fatalf("status: %d %s", r.status, r.body)
	}
	want := map[string]string{
		"Cross-Origin-Embedder-Policy":      "require-corp",
		"Cross-Origin-Opener-Policy":        "same-origin",
		"Cross-Origin-Resource-Policy":      "same-site",
		"Referrer-Policy":                   "no-referrer",
		"X-Content-Type-Options":            "nosniff",
		"X-Frame-Options":                   "DENY",
		"X-Permitted-Cross-Domain-Policies": "none",
		"Cache-Control":                     "no-store",
	}
	for k, v := range want {
		if got := r.header.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if !strings.Contains(r.header.Get("Permissions-Policy"), "microphone=()") ||
		!strings.Contains(r.header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatal("missing Permissions-Policy or CSP")
	}
	if r.header.Get("Strict-Transport-Security") != "" {
		t.Fatal("HSTS only over HTTPS")
	}
}

func TestUnknownRoutesUseUniformErrors(t *testing.T) {
	h := newHarness(t)

	nf := h.do(req{method: http.MethodGet, path: "/api/v1/nope"})
	mna := h.do(req{method: http.MethodDelete, path: "/api/v1/status"})

	if nf.status != http.StatusNotFound || !contains(string(nf.body), `"error"`) {
		t.Fatalf("404: %d %s", nf.status, nf.body)
	}
	if mna.status != http.StatusMethodNotAllowed || !contains(string(mna.body), `"error"`) {
		t.Fatalf("405: %d %s", mna.status, mna.body)
	}
}

// Defensa CSRF adicional: con cookie, un Origin ajeno en métodos que
// modifican se rechaza.
func TestCookieAuthRejectsCrossOriginWrites(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	lr := h.login("ana@example.com", false)

	cross := h.do(req{method: http.MethodPost, path: "/api/v1/users/logout", cookies: lr.cookies, headers: map[string]string{"Origin": "https://evil.example"}})
	same := h.do(req{method: http.MethodPost, path: "/api/v1/users/logout", cookies: lr.cookies, headers: map[string]string{"Origin": h.srv.URL}})

	if cross.status != http.StatusForbidden {
		t.Fatalf("cross-origin write: %d", cross.status)
	}
	if same.status != http.StatusNoContent {
		t.Fatalf("same-origin write: %d %s", same.status, same.body)
	}
	if c := cookieNamed(same.cookies, mid.CookieToken); c == nil || c.MaxAge >= 0 {
		t.Fatal("logout must clear the session cookie")
	}
}

func TestBodySizeAndContentType(t *testing.T) {
	h := newHarness(t)

	big := h.do(req{method: http.MethodPost, path: "/api/v1/users/login", raw: []byte(`{"username":"` + strings.Repeat("a", 2<<20) + `"}`)})
	form := h.do(req{method: http.MethodPost, path: "/api/v1/users/login", raw: []byte(`username=a`), headers: map[string]string{"Content-Type": "application/x-www-form-urlencoded"}})
	trailing := h.do(req{method: http.MethodPost, path: "/api/v1/users/login", raw: []byte(`{"username":"a@b.co","password":"x"}{}`)})

	if big.status != http.StatusRequestEntityTooLarge {
		t.Fatalf("big body: %d", big.status)
	}
	if form.status != http.StatusUnsupportedMediaType {
		t.Fatalf("form body: %d", form.status)
	}
	if trailing.status != http.StatusBadRequest {
		t.Fatalf("trailing data: %d", trailing.status)
	}
}
