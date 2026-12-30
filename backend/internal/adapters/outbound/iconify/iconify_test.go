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
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		icons := r.URL.Query().Get("icons")
		switch r.URL.Path + "?" + icons {
		case "/mdi.json?sofa":
			_, _ = w.Write([]byte(`{"prefix":"mdi","width":24,"height":24,"aliases":{},"icons":{"sofa":{"body":"<path d=\"M0 0\"/>"}}}`))
		case "/mdi.json?couch":
			_, _ = w.Write([]byte(`{"prefix":"mdi","width":24,"height":24,"aliases":{"couch":{"parent":"sofa","hFlip":true}},"icons":{"sofa":{"body":"<path d=\"M0 0\"/>"}}}`))
		case "/mdi.json?unknown":
			_, _ = w.Write([]byte(`{"prefix":"mdi","icons":{},"not_found":["unknown"]}`))
		case "/mdi.json?loop":
			_, _ = w.Write([]byte(`{"prefix":"mdi","aliases":{"loop":{"parent":"loop"}},"icons":{}}`))
		case "/nope.json?sofa":
			_, _ = w.Write([]byte(`404`))
		case "/mdi.json?huge":
			_, _ = w.Write([]byte(`{"icons":{"huge":{"body":"` + strings.Repeat(" ", 300<<10) + `"}}}`))
		case "/mdi.json?down":
			w.WriteHeader(http.StatusTooManyRequests)
		case "/mdi.json?garbage":
			_, _ = w.Write([]byte(`<html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	f := &Fetcher{Web: &webfetch.Fetcher{Client: srv.Client()}, BaseURL: srv.URL}
	ctx := context.Background()

	// Act + Assert
	svg, err := f.FetchIconify(ctx, "mdi", "sofa")
	want := `<svg xmlns="http://www.w3.org/2000/svg" width="1em" height="1em" viewBox="0 0 24 24"><path d="M0 0"/></svg>`
	if err != nil || string(svg) != want {
		t.Fatalf("svg=%q err=%v", svg, err)
	}
	svg, err = f.FetchIconify(ctx, "mdi", "couch")
	if err != nil || !strings.Contains(string(svg), `<g transform="translate(24 0) scale(-1 1)"><path d="M0 0"/></g>`) {
		t.Fatalf("alias: svg=%q err=%v", svg, err)
	}
	for _, c := range [][2]string{{"mdi", "unknown"}, {"mdi", "loop"}, {"nope", "sofa"}, {"mdi", "huge"}, {"mdi", "missing"}, {"mdi", "../etc"}} {
		if _, err := f.FetchIconify(ctx, c[0], c[1]); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("%s:%s: want validation error, got %v", c[0], c[1], err)
		}
	}
	for _, name := range []string{"down", "garbage"} {
		if _, err := f.FetchIconify(ctx, "mdi", name); !errors.Is(err, out.ErrUpstream) {
			t.Errorf("%s: want ErrUpstream, got %v", name, err)
		}
	}
}

func TestIconSetSVGTransforms(t *testing.T) {
	// Arrange
	body := "<path/>"
	w, h := 20.0, 10.0
	set := iconSet{Width: &w, Height: &h, Icons: map[string]iconProps{
		"r1":   {Body: &body, Rotate: 1},
		"vf":   {Body: &body, VFlip: true},
		"both": {Body: &body, HFlip: true, VFlip: true},
	}}

	// Act + Assert
	cases := map[string]string{
		"r1":   `viewBox="0 0 10 20"><g transform="rotate(90 5 5)"><path/></g>`,
		"vf":   `viewBox="0 0 20 10"><g transform="translate(0 10) scale(1 -1)"><path/></g>`,
		"both": `viewBox="0 0 20 10"><g transform="rotate(180 10 5)"><path/></g>`,
	}
	for name, want := range cases {
		got, ok := set.svg(name)
		if !ok || !strings.Contains(got, want) {
			t.Errorf("%s: got %q", name, got)
		}
	}
}
