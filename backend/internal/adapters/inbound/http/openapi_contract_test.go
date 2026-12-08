package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	httpapi "github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/apidocs"
	v1 "github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/v1"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
)

// Los casos de uso no se invocan: chi.Walk solo necesita que las rutas
// condicionales estén montadas.
type (
	attachments struct{ in.AttachmentUseCase }
	transfer    struct{ in.TransferUseCase }
	actions     struct{ in.ActionsUseCase }
	labels      struct{ in.LabelUseCase }
	products    struct{ in.ProductUseCase }
)

func fullRouter(t *testing.T) chi.Router {
	t.Helper()
	r, _ := httpapi.New(httpapi.Config{
		Logger: zerolog.Nop(), MaxBody: 1 << 20, MaxImportBody: 1 << 20,
		Controller: &v1.Controller{
			Attachments: attachments{}, Transfer: transfer{}, Actions: actions{},
			Labels: labels{}, Products: products{},
		},
		Events:  http.NotFoundHandler(),
		APIDocs: apidocs.Handler(),
	})
	return r
}

// routeKey normaliza "GET /api/v1/entities/{id}/" a "GET /v1/entities/{id}".
func routeKey(method, pattern string) string {
	p := strings.TrimPrefix(pattern, "/api")
	if len(p) > 1 {
		p = strings.TrimSuffix(p, "/")
	}
	return method + " " + p
}

// TestOpenAPIMatchesRouter garantiza que el contrato publicado (y por tanto
// data-contracts.ts) describe exactamente las rutas que monta el router: una
// ruta sin anotación o una anotación sin ruta rompen el build (Docs as Code).
func TestOpenAPIMatchesRouter(t *testing.T) {
	// Arrange
	var spec struct {
		OpenAPI string                                `json:"openapi"`
		Paths   map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(apidocs.Spec, &spec); err != nil {
		t.Fatalf("openapi.json: %v", err)
	}
	documented := map[string]bool{}
	for path, ops := range spec.Paths {
		for method := range ops {
			documented[strings.ToUpper(method)+" "+path] = true
		}
	}

	// Act
	mounted := map[string]bool{}
	err := chi.Walk(fullRouter(t), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if strings.HasPrefix(route, "/api/") {
			mounted[routeKey(method, route)] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Assert
	if !strings.HasPrefix(spec.OpenAPI, "3.") {
		t.Errorf("openapi = %q, want 3.x", spec.OpenAPI)
	}
	var missing, extra []string
	for k := range mounted {
		if !documented[k] {
			missing = append(missing, k)
		}
	}
	for k := range documented {
		if !mounted[k] {
			extra = append(extra, k)
		}
	}
	slices.Sort(missing)
	slices.Sort(extra)
	if len(missing) > 0 {
		t.Errorf("rutas sin documentar (añade anotaciones swag y ejecuta task generate):\n  %s", strings.Join(missing, "\n  "))
	}
	if len(extra) > 0 {
		t.Errorf("operaciones documentadas sin ruta:\n  %s", strings.Join(extra, "\n  "))
	}
}

func TestSwaggerUIServesSpecWithStrictCSP(t *testing.T) {
	r := fullRouter(t)
	cases := map[string]struct {
		status      int
		contentType string
	}{
		"/swagger/doc.json":               {http.StatusOK, "application/json"},
		"/swagger/index.html":             {http.StatusOK, "text/html"},
		"/swagger/swagger-initializer.js": {http.StatusOK, "text/javascript"},
		"/swagger/swagger-ui-bundle.js":   {http.StatusOK, "javascript"},
		"/swagger/swagger-ui.js.map":      {http.StatusNotFound, ""},
		"/swagger":                        {http.StatusMovedPermanently, ""},
	}
	for path, want := range cases {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()

			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

			if rec.Code != want.status {
				t.Fatalf("status = %d, want %d", rec.Code, want.status)
			}
			if !strings.Contains(rec.Header().Get("Content-Type"), want.contentType) {
				t.Errorf("Content-Type = %q, want %q", rec.Header().Get("Content-Type"), want.contentType)
			}
			csp := rec.Header().Get("Content-Security-Policy")
			if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-eval") {
				t.Errorf("CSP = %q", csp)
			}
			if rec.Header().Get("X-Frame-Options") != "DENY" {
				t.Error("security headers must also apply to /swagger")
			}
		})
	}
}

func TestSwaggerInitializerLoadsLocalSpec(t *testing.T) {
	rec := httptest.NewRecorder()

	fullRouter(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/swagger/swagger-initializer.js", nil))

	body := rec.Body.String()
	if !strings.Contains(body, `url: "./doc.json"`) || strings.Contains(body, "petstore") {
		t.Fatalf("initializer must load ./doc.json, got:\n%s", body)
	}
}
