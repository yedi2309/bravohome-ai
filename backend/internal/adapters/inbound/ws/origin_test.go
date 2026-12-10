package ws_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/mid"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/ws"
)

// Detrás del sidecar (ADR-018) el Host es el del contenedor y el navegador
// envía el Origin público: solo un proxy de confianza puede aportar ese host
// con X-Forwarded-Host.
func TestSameOriginBehindProxy(t *testing.T) {
	cases := []struct {
		name    string
		trust   bool
		origin  string
		fwdHost string
		want    bool
	}{
		{"direct same host", false, "http://bravohome:7745", "", true},
		{"no origin", false, "", "", true},
		{"trusted proxy public host", true, "http://localhost:7746", "localhost:7746", true},
		{"untrusted proxy header ignored", false, "http://localhost:7746", "localhost:7746", false},
		{"trusted proxy other origin", true, "https://evil.example", "localhost:7746", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Arrange
			r := httptest.NewRequest(http.MethodGet, "http://bravohome:7745/api/v1/ws/events", nil)
			if c.origin != "" {
				r.Header.Set("Origin", c.origin)
			}
			if c.fwdHost != "" {
				r.Header.Set("X-Forwarded-Host", c.fwdHost)
			}
			var got bool
			check := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = ws.SameOrigin(r) })

			// Act
			mid.ClientInfo(c.trust)(check).ServeHTTP(httptest.NewRecorder(), r)

			// Assert
			if got != c.want {
				t.Fatalf("SameOrigin = %v, want %v", got, c.want)
			}
		})
	}
}
