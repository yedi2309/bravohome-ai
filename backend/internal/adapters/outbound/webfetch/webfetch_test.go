package webfetch

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

func TestSafeURL(t *testing.T) {
	for _, ok := range []string{"https://shop.example/p?x=1", "http://a.example"} {
		if _, valid := SafeURL(ok); !valid {
			t.Errorf("%q rejected", ok)
		}
	}
	for _, bad := range []string{"", "javascript:alert(1)", "file:///etc/passwd", "https://user:pw@x.example", "/relative", "ftp://x", "https://" + strings.Repeat("a", MaxURLLength)} {
		if _, valid := SafeURL(bad); valid {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestExtractImages(t *testing.T) {
	page := []byte(`<html><head>
		<meta property="og:image" content="/img/a.jpg">
		<meta name="twitter:image" content="https://cdn.example/b.png">
		<meta property="og:image:secure_url" content="javascript:alert(1)">
		<meta property="og:title" content="https://not-an-image">
		</head><body><img id="landingImage" data-old-hires="https://m.media.example/c.jpg" src="x"></body></html>`)
	base, _ := url.Parse("https://shop.example/p/1")
	got := ExtractImages(page, base)
	want := []string{"https://shop.example/img/a.jpg", "https://cdn.example/b.png", "https://m.media.example/c.jpg"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFetcherLimitsAndTypes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/big":
			_, _ = w.Write(bytes.Repeat([]byte("x"), MaxPageBytes+10))
		case "/svg":
			_, _ = w.Write([]byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg">` + strings.Repeat(" ", 6000) + `</svg>`))
		case "/json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	f := &Fetcher{Client: srv.Client()}
	ctx := context.Background()
	if _, err := f.PageImages(ctx, srv.URL+"/big"); !errors.Is(err, out.ErrTooLarge) {
		t.Errorf("big page: %v", err)
	}
	if _, err := f.PageImages(ctx, srv.URL+"/json"); !errors.Is(err, ErrRejected) {
		t.Errorf("non-html page: %v", err)
	}
	if _, err := f.Image(ctx, srv.URL+"/svg"); !errors.Is(err, ErrRejected) {
		t.Errorf("svg must be rejected: %v", err)
	}
	var se *StatusError
	if _, err := f.Image(ctx, srv.URL+"/missing"); !errors.As(err, &se) || se.Code != 404 || !errors.Is(err, ErrRejected) {
		t.Errorf("404: %v", err)
	}
	https := &Fetcher{Client: srv.Client(), HTTPSOnly: true}
	if _, err := https.Image(ctx, srv.URL+"/svg"); !errors.Is(err, ErrRejected) {
		t.Errorf("http with HTTPSOnly: %v", err)
	}
}
