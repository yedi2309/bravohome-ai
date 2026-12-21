package imagesearch

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
)

// noisyPNG genera un PNG de w×h con ruido: no se comprime por debajo del
// mínimo de 5 KB que exige la descarga.
func noisyPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	seed := uint32(w*7919 + h)
	for y := range h {
		for x := range w {
			seed = seed*1664525 + 1013904223
			img.Set(x, y, color.RGBA{uint8(seed >> 24), uint8(seed >> 16), uint8(seed >> 8), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFitBucket(t *testing.T) {
	cases := []struct {
		name string
		w, h int
		want int
	}{
		{"4:3 exacto", 800, 600, fitBucketGood},
		{"cuadrada", 500, 500, fitBucketGood},
		{"3:2 cerca de 4:3", 900, 600, fitBucketGood},
		{"16:9", 1600, 900, fitBucketFair},
		{"2:3 vertical", 400, 600, fitBucketFair},
		{"panorámica 4:1", 1200, 300, fitBucketPoor},
		{"muy vertical 1:3", 200, 600, fitBucketPoor},
		{"desconocida", 0, 0, fitBucketFair},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Act
			got := fitBucket(c.w, c.h)

			// Assert
			if got != c.want {
				t.Fatalf("fitBucket(%d, %d) = %d, want %d", c.w, c.h, got, c.want)
			}
		})
	}
}

func TestDataURLSize(t *testing.T) {
	// Arrange
	url := "data:image/png;base64," + base64.StdEncoding.EncodeToString(noisyPNG(t, 64, 48))

	// Act
	w, h := dataURLSize(url)
	bw, bh := dataURLSize("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(fakeJPEG))

	// Assert
	if w != 64 || h != 48 {
		t.Fatalf("size = %dx%d, want 64x48", w, h)
	}
	if bw != 0 || bh != 0 {
		t.Fatalf("unreadable image should be 0x0, got %dx%d", bw, bh)
	}
}

func TestDownloadPrefersFrameRatios(t *testing.T) {
	// Arrange: en orden de relevancia, panorámica, vertical, 4:3, cuadrada y 16:9.
	sizes := map[string][2]int{
		"wide": {240, 60}, "tall": {50, 150}, "fit": {120, 90}, "square": {100, 100}, "hd": {160, 90},
	}
	order := []string{"wide", "tall", "fit", "square", "hd"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := sizes[strings.TrimPrefix(r.URL.Path, "/")]
		_, _ = w.Write(noisyPNG(t, s[0], s[1]))
	}))
	t.Cleanup(srv.Close)
	s, err := New(Options{Wikimedia: true, Images: &webfetch.Fetcher{Client: srv.Client()}})
	if err != nil {
		t.Fatal(err)
	}
	var hits []hit
	for _, n := range order {
		hits = append(hits, hit{urls: []string{fmt.Sprintf("%s/%s", srv.URL, n)}, title: n})
	}

	// Act
	cs := s.download(context.Background(), hits)

	// Assert: primero las que encajan, luego las intermedias y al final el resto,
	// conservando la relevancia dentro de cada grupo.
	var got []string
	for _, c := range cs {
		got = append(got, c.Title)
	}
	if want := "fit|square|hd|wide|tall"; strings.Join(got, "|") != want {
		t.Fatalf("got %v, want %s", got, want)
	}
}

func TestDownloadCapsAtMaxResults(t *testing.T) {
	// Arrange
	img := noisyPNG(t, 80, 60)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(img) }))
	t.Cleanup(srv.Close)
	s, err := New(Options{Wikimedia: true, Images: &webfetch.Fetcher{Client: srv.Client()}})
	if err != nil {
		t.Fatal(err)
	}
	var hits []hit
	for i := range MaxCandidates {
		hits = append(hits, hit{urls: []string{fmt.Sprintf("%s/%d.png", srv.URL, i)}, title: fmt.Sprint(i)})
	}

	// Act
	cs := s.download(context.Background(), hits)

	// Assert
	if len(cs) != MaxResults || cs[0].Title != "0" || cs[MaxResults-1].Title != fmt.Sprint(MaxResults-1) {
		t.Fatalf("got %d results, first %q", len(cs), cs[0].Title)
	}
}
