package barcode

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"image"
	"image/png"
	"math/rand/v2" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used -- datos de prueba, no criptografía.
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/security"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

const ean = "5901234123457"

func photo(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	r := rand.New(rand.NewPCG(3, 4))
	for i := range img.Pix {
		img.Pix[i] = byte(r.IntN(256))
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// testPolicy permite loopback (servidores falsos) y bloquea el resto como
// en producción.
var testPolicy = security.NetPolicy{BlockCloudMetadata: true, BlockBogonNets: true}

func setup(t *testing.T, failAll bool) (*Lookup, *atomic.Value) {
	t.Helper()
	img := photo(t)
	images := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(img) }))
	t.Cleanup(images.Close)
	gotToken := &atomic.Value{}
	gotUA := &atomic.Value{}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failAll {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		switch {
		case r.URL.Path == "/upc/prod/trial/lookup" && r.URL.Query().Get("upc") == ean:
			_, _ = w.Write([]byte(`{"code":"OK","items":[{"title":"Widget\u0000 Pro","brand":"ACME","model":"W-1","images":["` + images.URL + `/w.png"]},{"title":""}]}`))
		case r.URL.Path == "/spider/v1/lookup":
			gotToken.Store(r.Header.Get("token"))
			_, _ = w.Write([]byte(`{"item_attributes":{"title":"Widget Spider","image":"http://insecure.example/x.png"}}`))
		case r.URL.Path == "/off/api/v2/product/"+ean+".json":
			gotUA.Store(r.Header.Get("User-Agent"))
			_, _ = w.Write([]byte(`{"status":1,"product":{"product_name":"Galletas","brands":"Marca, Otra","image_front_url":"` + images.URL + `/g.png"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(api.Close)

	pool := x509.NewCertPool()
	pool.AddCert(images.Certificate())
	imgClient := security.NewGuard("barcode", testPolicy, nil).HTTPClient(5 * time.Second)
	imgClient.Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	l := New(Options{
		SpiderToken: "spider-secret", OpenFactsContact: "admin@example.org",
		API:    &webfetch.Fetcher{Client: security.NewGuard("barcode", testPolicy, nil).HTTPClient(5 * time.Second)},
		Images: &webfetch.Fetcher{Client: imgClient, HTTPSOnly: true},
		BaseURLs: map[string]string{
			SourceUPCItemDB: api.URL + "/upc", SourceBarcodeSpider: api.URL + "/spider",
			SourceOpenFoodFacts: api.URL + "/off", SourceOpenBeautyFacts: api.URL + "/obf",
			SourceOpenProductsFacts: api.URL + "/opf",
		},
	})
	t.Cleanup(func() {
		if v, _ := gotUA.Load().(string); !failAll && !strings.Contains(v, "admin@example.org") {
			t.Errorf("Open Food Facts User-Agent = %q", v)
		}
	})
	return l, gotToken
}

func TestLookupQueriesAllSourcesInOrder(t *testing.T) {
	// Arrange
	l, token := setup(t, false)

	// Act
	res, err := l.Lookup(context.Background(), ean)
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 3 {
		t.Fatalf("results = %+v", res)
	}
	if res[0].SearchEngine != SourceUPCItemDB || res[0].Name != "Widget Pro" || res[0].Manufacturer != "ACME" || res[0].Barcode != ean {
		t.Errorf("upcitemdb = %+v", res[0])
	}
	if !strings.HasPrefix(res[0].ImageBase64, "data:image/png;base64,") {
		t.Error("https image not downloaded")
	}
	if res[1].SearchEngine != SourceBarcodeSpider || res[1].ImageBase64 != "" {
		t.Errorf("spider = %+v (http images must be skipped)", res[1])
	}
	if token.Load() != "spider-secret" {
		t.Error("barcodespider token not sent in header")
	}
	if res[2].SearchEngine != SourceOpenFoodFacts || res[2].Manufacturer != "Marca" || res[2].ImageBase64 == "" {
		t.Errorf("openfoodfacts = %+v", res[2])
	}
}

func TestLookupAllSourcesFailing(t *testing.T) {
	l, _ := setup(t, true)
	if _, err := l.Lookup(context.Background(), ean); !errors.Is(err, out.ErrUpstream) {
		t.Fatalf("want ErrUpstream, got %v", err)
	}
}

func TestLookupSkipsSpiderWithoutToken(t *testing.T) {
	l, token := setup(t, false)
	l.opts.SpiderToken = ""
	res, err := l.Lookup(context.Background(), ean)
	if err != nil || len(res) != 2 || token.Load() != nil {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}
