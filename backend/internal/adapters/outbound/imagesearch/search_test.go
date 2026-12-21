package imagesearch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// fakeJPEG supera el mínimo de 5 KB y se detecta como image/jpeg.
var fakeJPEG = append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte{0}, 6000)...)

type fake struct {
	srv       *httptest.Server
	wikiQuery atomic.Value
	searxLang atomic.Value
	failWiki  bool
}

func newFake(t *testing.T) *fake {
	t.Helper()
	f := &fake{}
	mux := http.NewServeMux()
	mux.HandleFunc("/wiki/{lang}/api.php", func(w http.ResponseWriter, r *http.Request) {
		if f.failWiki {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		f.wikiQuery.Store(r.URL.Query().Get("gsrsearch"))
		lang := r.PathValue("lang")
		_, _ = fmt.Fprintf(w, `{"query":{"pages":[
			{"title":"Second","index":2,"fullurl":"https://%[1]s.wikipedia.org/wiki/Second","thumbnail":{"source":"%[2]s/img/%[1]s-2.jpg"}},
			{"title":"Logo","index":3,"thumbnail":{"source":"%[2]s/img/logo.svg.png"}},
			{"title":"First","index":1,"fullurl":"https://%[1]s.wikipedia.org/wiki/First","thumbnail":{"source":"%[2]s/img/%[1]s-1.jpg"}},
			{"title":"No image","index":4}
		]}}`, lang, f.srv.URL)
	})
	mux.HandleFunc("/commons/api.php", func(w http.ResponseWriter, r *http.Request) {
		if f.failWiki {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		_, _ = fmt.Fprintf(w, `{"query":{"pages":[
			{"title":"File:Switch photo.jpg","index":1,"imageinfo":[{"thumburl":"%[1]s/img/c-1.jpg","url":"%[1]s/img/c-1-full.jpg",
			 "descriptionurl":"https://commons.wikimedia.org/wiki/File:Switch_photo.jpg","extmetadata":{"LicenseShortName":{"value":"CC BY-SA 4.0"}}}]},
			{"title":"File:Duplicate.jpg","index":2,"imageinfo":[{"thumburl":"%[1]s/img/es-1.jpg"}]}
		]}}`, f.srv.URL)
	})
	mux.HandleFunc("/searx/search", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("format") != "json" || r.URL.Query().Get("categories") != "images" {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		f.searxLang.Store(r.URL.Query().Get("language"))
		_, _ = fmt.Fprintf(w, `{"results":[
			{"url":"https://shop.example/siren","title":"Siren ZW164","img_src":"%[1]s/img/missing.jpg","thumbnail_src":"%[1]s/img/s-thumb.jpg"},
			{"url":"https://evil.example","title":"Unsafe","img_src":"file:///etc/passwd"}
		]}`, f.srv.URL)
	})
	mux.HandleFunc("/img/{name}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("name") == "missing.jpg" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(fakeJPEG)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fake) search(t *testing.T, wikimedia bool, searx string) *Search {
	t.Helper()
	fetch := &webfetch.Fetcher{Client: f.srv.Client()}
	s, err := New(Options{
		Wikimedia: wikimedia, SearXNGURL: searx, API: fetch, SearXNG: fetch, Images: fetch,
		WikipediaURL: f.srv.URL + "/wiki/%s/api.php", CommonsURL: f.srv.URL + "/commons/api.php",
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func sources(cs []dto.ImageCandidate) []string {
	r := make([]string, len(cs))
	for i, c := range cs {
		r[i] = c.Provider + ":" + c.Title
	}
	return r
}

func TestSearchMergesProvidersInOrder(t *testing.T) {
	// Arrange
	f := newFake(t)
	s := f.search(t, true, f.srv.URL+"/searx/")

	// Act
	cs, err := s.Search(context.Background(), dto.ImageSearchCmd{Query: "  Aeotec   siren ", Language: "es-ES"})
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"wikipedia:First", "wikipedia:Second", "wikipedia:First", "wikipedia:Second",
		"searxng:Siren ZW164", "commons:Switch photo",
	}
	if got := sources(cs); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v, want %v", got, want)
	}
	if !strings.HasPrefix(cs[0].ImageBase64, "data:image/jpeg;base64,") {
		t.Fatalf("not a data URL: %.40s", cs[0].ImageBase64)
	}
	if cs[0].Source != "https://es.wikipedia.org/wiki/First" || cs[2].Source != "https://en.wikipedia.org/wiki/First" {
		t.Fatalf("wrong sources: %q, %q", cs[0].Source, cs[2].Source)
	}
	if c := cs[5]; c.License != "CC BY-SA 4.0" || c.Source != "https://commons.wikimedia.org/wiki/File:Switch_photo.jpg" {
		t.Fatalf("commons attribution: %+v", c)
	}
	if q, _ := f.wikiQuery.Load().(string); q != "Aeotec siren" {
		t.Fatalf("query not normalised: %q", q)
	}
	if l, _ := f.searxLang.Load().(string); l != "es-ES" {
		t.Fatalf("searxng language: %q", l)
	}
}

func TestSearchOnlySearXNG(t *testing.T) {
	// Arrange
	f := newFake(t)
	s := f.search(t, false, f.srv.URL+"/searx")

	// Act
	cs, err := s.Search(context.Background(), dto.ImageSearchCmd{Query: "siren"})
	// Assert
	if err != nil || len(cs) != 1 || cs[0].Provider != ProviderSearXNG {
		t.Fatalf("got %v, %v", sources(cs), err)
	}
	if cs[0].Source != "https://shop.example/siren" {
		t.Fatalf("source: %q", cs[0].Source)
	}
}

func TestSearchAllProvidersFail(t *testing.T) {
	// Arrange
	f := newFake(t)
	f.failWiki = true
	s := f.search(t, true, "")

	// Act
	_, err := s.Search(context.Background(), dto.ImageSearchCmd{Query: "switch", Language: "en"})

	// Assert
	if !errors.Is(err, out.ErrUpstream) {
		t.Fatalf("want ErrUpstream, got %v", err)
	}
}

func TestSearchPartialFailureStillReturns(t *testing.T) {
	// Arrange
	f := newFake(t)
	f.failWiki = true
	s := f.search(t, true, f.srv.URL+"/searx")

	// Act
	cs, err := s.Search(context.Background(), dto.ImageSearchCmd{Query: "siren"})

	// Assert
	if err != nil || len(cs) != 1 {
		t.Fatalf("got %v, %v", sources(cs), err)
	}
}

func TestNewRejectsUnsafeSearXNGURL(t *testing.T) {
	for _, u := range []string{"ftp://searx", "http://user:pw@searx", "searx:8080", "javascript:alert(1)"} {
		// Act
		_, err := New(Options{SearXNGURL: u})

		// Assert
		if !errors.Is(err, ErrBadURL) {
			t.Errorf("%q: want ErrBadURL, got %v", u, err)
		}
	}
}

func TestEnabled(t *testing.T) {
	// Arrange
	none, _ := New(Options{})
	wiki, _ := New(Options{Wikimedia: true})

	// Assert
	if none.Enabled() || !wiki.Enabled() {
		t.Fatal("Enabled does not reflect the providers")
	}
}

func TestWikiLang(t *testing.T) {
	cases := map[string]string{"es-ES": "es", "EN": "en", "": "en", "x": "en", "../a": "en", "ast": "ast", "e1": "en"}
	for in, want := range cases {
		if got := wikiLang(in); got != want {
			t.Errorf("wikiLang(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAbsURL(t *testing.T) {
	if got := absURL(" //img.example/a.jpg "); got != "https://img.example/a.jpg" {
		t.Fatalf("got %q", got)
	}
	if got := absURL("http://img.example/a.jpg"); got != "http://img.example/a.jpg" {
		t.Fatalf("got %q", got)
	}
}

func TestMergeCapsAndDeduplicates(t *testing.T) {
	// Arrange
	var many []hit
	for i := range MaxResults + 3 {
		many = append(many, hit{urls: []string{fmt.Sprintf("https://x.example/%d.jpg", i)}})
	}
	dup := []hit{{urls: []string{"https://x.example/0.jpg"}}, {urls: []string{"not a url"}}}

	// Act
	got := merge([][]hit{dup, many}, MaxResults)

	// Assert
	if len(got) != MaxResults || got[0].urls[0] != "https://x.example/0.jpg" || got[1].urls[0] != "https://x.example/1.jpg" {
		t.Fatalf("unexpected merge: %d hits, first %v", len(got), got[0].urls)
	}
}
