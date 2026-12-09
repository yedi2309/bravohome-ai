package static_test

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/static"
)

const inline = `window.__NUXT__={};`

var index = []byte(`<!DOCTYPE html><html><head><script src="/set-theme.js"></script>` +
	`<script type="module" src="/_nuxt/entry.js"></script></head><body><div id="__nuxt"></div>` +
	`<script>` + inline + `</script>` +
	`<script type="application/json" id="__NUXT_DATA__">[1]</script></body></html>`)

func newHandler(t *testing.T) http.Handler {
	t.Helper()
	h := static.NewFS(fstest.MapFS{
		"index.html":           {Data: index},
		"_nuxt/entry.js":       {Data: []byte("console.log(1)")},
		"_nuxt/entry.js.map":   {Data: []byte("{}")},
		"sw.js":                {Data: []byte("self")},
		"favicon.svg":          {Data: []byte("<svg/>")},
		"manifest.webmanifest": {Data: []byte("{}")},
	})
	if h == nil {
		t.Fatal("handler is nil with index.html present")
	}
	return h
}

func get(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestSPAFallbackServesIndexWithCSP(t *testing.T) {
	h := newHandler(t)
	for _, p := range []string{"/", "/home", "/item/abc", "/collection/tools", "/index.html"} {
		rec := get(t, h, http.MethodGet, p)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", p, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `id="__nuxt"`) {
			t.Fatalf("%s: body is not index.html", p)
		}
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "frame-ancestors 'none'") || !strings.Contains(csp, "object-src 'none'") {
			t.Fatalf("%s: weak CSP %q", p, csp)
		}
		if rec.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: index must be revalidated", p)
		}
	}
}

func TestCSPAllowsOnlyTheInlineScriptsByHash(t *testing.T) {
	sum := sha256.Sum256([]byte(inline))
	want := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	hashes := static.InlineScriptHashes(index)
	if len(hashes) != 1 || hashes[0] != want {
		t.Fatalf("hashes = %v, want [%s] (src scripts and JSON blocks excluded)", hashes, want)
	}
	csp := static.BuildCSP(index)
	if strings.Contains(csp, "'unsafe-eval'") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Fatalf("script-src must not allow eval or arbitrary inline code: %q", csp)
	}
	if !strings.Contains(csp, want) {
		t.Fatalf("CSP lacks inline hash: %q", csp)
	}
}

func TestStaticFilesAndCaching(t *testing.T) {
	h := newHandler(t)
	rec := get(t, h, http.MethodGet, "/_nuxt/entry.js")
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Fatalf("asset: %d %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("hashed assets must be immutable: %q", rec.Header().Get("Cache-Control"))
	}
	if rec := get(t, h, http.MethodGet, "/sw.js"); rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("sw.js must be revalidated")
	}
	// Un script que falta nunca se responde con HTML (evita errores MIME
	// confusos y que la SPA se cargue como script).
	if rec := get(t, h, http.MethodGet, "/_nuxt/missing.js"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset: %d", rec.Code)
	}
	if rec := get(t, h, http.MethodGet, "/_nuxt/entry.js.map"); rec.Code != http.StatusNotFound {
		t.Fatalf("source maps must not be served: %d", rec.Code)
	}
}

func TestPathTraversalStaysInsideTheBundle(t *testing.T) {
	h := newHandler(t)
	for _, p := range []string{"/../../etc/passwd", "/_nuxt/../../go.mod", "/%2e%2e/%2e%2e/etc/passwd"} {
		rec := get(t, h, http.MethodGet, p)
		if strings.Contains(rec.Body.String(), "root:") || strings.Contains(rec.Body.String(), "module ") {
			t.Fatalf("%s leaked a file outside the bundle", p)
		}
	}
}

func TestCompatibilityRedirects(t *testing.T) {
	h := newHandler(t)
	cases := []struct {
		target, location string
		code             int
	}{
		{"/items", "/search", http.StatusPermanentRedirect},
		{"/items?q=drill&page=2", "/search?q=drill&page=2", http.StatusPermanentRedirect},
		{"/label/abc", "/tag/abc", http.StatusPermanentRedirect},
		{"/a/000-001", "/assets/000-001", http.StatusMovedPermanently},
	}
	for _, c := range cases {
		rec := get(t, h, http.MethodGet, c.target)
		if rec.Code != c.code || rec.Header().Get("Location") != c.location {
			t.Fatalf("%s: %d %q, want %d %q", c.target, rec.Code, rec.Header().Get("Location"), c.code, c.location)
		}
	}
}

func TestOnlyGetAndHead(t *testing.T) {
	h := newHandler(t)
	if rec := get(t, h, http.MethodPost, "/home"); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", rec.Code)
	}
	if rec := get(t, h, http.MethodHead, "/home"); rec.Code != http.StatusOK {
		t.Fatalf("HEAD: %d", rec.Code)
	}
}

func TestWithoutIndexTheHandlerIsDisabled(t *testing.T) {
	if h := static.NewFS(fstest.MapFS{".gitkeep": {Data: nil}}); h != nil {
		t.Fatal("expected nil handler without index.html")
	}
}

// Nuxt 4.7 genera un import map en línea: Chrome lo trata como script y
// exige que script-src lo autorice. Se hashea como cualquier otro script.
func TestCSPHashesInlineImportMap(t *testing.T) {
	const importMap = `{"imports":{"#entry":"/_nuxt/entry.js"}}`
	html := []byte(`<html><head><script type="importmap">` + importMap + `</script>` +
		`<script type="speculationrules">{"prerender":[]}</script></head></html>`)
	sum := sha256.Sum256([]byte(importMap))
	want := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"

	hashes := static.InlineScriptHashes(html)

	if len(hashes) != 1 || hashes[0] != want {
		t.Fatalf("hashes = %v, want only the import map %s", hashes, want)
	}
}
