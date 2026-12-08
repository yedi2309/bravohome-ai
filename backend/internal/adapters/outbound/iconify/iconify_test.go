package iconify

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

func TestFetchIconify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mdi/sofa.svg":
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>`))
		case "/mdi/unknown.svg":
			_, _ = w.Write([]byte(`404`))
		case "/mdi/huge.svg":
			_, _ = w.Write([]byte("<svg>" + strings.Repeat(" ", 300<<10) + "</svg>"))
		case "/mdi/down.svg":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	f := &Fetcher{Web: &webfetch.Fetcher{Client: srv.Client()}, BaseURL: srv.URL}
	ctx := context.Background()

	svg, err := f.FetchIconify(ctx, "mdi", "sofa")
	if err != nil || !strings.HasPrefix(string(svg), "<svg") {
		t.Fatalf("svg=%q err=%v", svg, err)
	}
	for _, name := range []string{"unknown", "huge", "missing", "../etc"} {
		if _, err := f.FetchIconify(ctx, "mdi", name); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("%s: want validation error, got %v", name, err)
		}
	}
	if _, err := f.FetchIconify(ctx, "mdi", "down"); !errors.Is(err, out.ErrUpstream) {
		t.Errorf("down: want ErrUpstream, got %v", err)
	}
}
