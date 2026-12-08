// Package barcode implementa out.BarcodeLookup: consulta un EAN/UPC en
// varias bases de datos públicas a la vez y descarga la foto del producto
// (solo HTTPS) con la guardia SSRF.
package barcode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Límites de la consulta.
const (
	DefaultTimeout   = 20 * time.Second
	maxAPIResponse   = 1 << 20
	maxItemsPerAPI   = 3
	maxNameLen       = 255
	maxDescription   = 1000
	maxShortFieldLen = 255
)

// Fuentes y sus URL base (sustituibles en tests).
const (
	SourceUPCItemDB         = "upcitemdb"
	SourceBarcodeSpider     = "barcodespider"
	SourceOpenFoodFacts     = "openfoodfacts"
	SourceOpenBeautyFacts   = "openbeautyfacts"
	SourceOpenProductsFacts = "openproductsfacts"
)

// DefaultBaseURLs son los endpoints públicos.
var DefaultBaseURLs = map[string]string{
	SourceUPCItemDB:         "https://api.upcitemdb.com",
	SourceBarcodeSpider:     "https://api.barcodespider.com",
	SourceOpenFoodFacts:     "https://world.openfoodfacts.org",
	SourceOpenBeautyFacts:   "https://world.openbeautyfacts.org",
	SourceOpenProductsFacts: "https://world.openproductsfacts.org",
}

// Options configura el adaptador (BRAVOHOME_BARCODE_*).
type Options struct {
	// SpiderToken habilita barcodespider.com.
	SpiderToken string
	// OpenFactsContact se añade al User-Agent, como piden las APIs Open*Facts.
	OpenFactsContact string
	// API consulta las bases de datos; Images descarga fotos (HTTPSOnly).
	API    *webfetch.Fetcher
	Images *webfetch.Fetcher
	// BaseURLs sustituye endpoints (tests); los ausentes usan los públicos.
	BaseURLs map[string]string
	Timeout  time.Duration
}

// Lookup implementa out.BarcodeLookup.
type Lookup struct {
	opts Options
}

var _ out.BarcodeLookup = (*Lookup)(nil)

// New crea el adaptador.
func New(o Options) *Lookup {
	if o.Timeout <= 0 {
		o.Timeout = DefaultTimeout
	}
	return &Lookup{opts: o}
}

func (l *Lookup) base(source string) string {
	if b, ok := l.opts.BaseURLs[source]; ok {
		return strings.TrimRight(b, "/")
	}
	return DefaultBaseURLs[source]
}

// candidate es un producto encontrado antes de descargar la foto.
type candidate struct {
	dto.BarcodeProduct
	imageURL string
}

type provider struct {
	source string
	query  func(ctx context.Context, code string) ([]candidate, error)
}

// Lookup consulta todas las fuentes en paralelo. Devuelve los resultados
// en el orden de las fuentes; si todas fallan devuelve out.ErrUpstream.
func (l *Lookup) Lookup(ctx context.Context, code string) ([]dto.BarcodeProduct, error) {
	ctx, cancel := context.WithTimeout(ctx, l.opts.Timeout)
	defer cancel()
	providers := []provider{{SourceUPCItemDB, l.upcItemDB}}
	if l.opts.SpiderToken != "" {
		providers = append(providers, provider{SourceBarcodeSpider, l.barcodeSpider})
	}
	for _, s := range []string{SourceOpenFoodFacts, SourceOpenBeautyFacts, SourceOpenProductsFacts} {
		providers = append(providers, provider{s, l.openFacts(s)})
	}
	results := make([][]candidate, len(providers))
	errs := make([]error, len(providers))
	var wg sync.WaitGroup
	for i, p := range providers {
		wg.Go(func() {
			cs, err := p.query(ctx, code)
			for j := range cs {
				cs[j].SearchEngine, cs[j].Barcode = p.source, code
				if cs[j].imageURL != "" && l.opts.Images != nil {
					if img, err := l.opts.Images.Image(ctx, cs[j].imageURL); err == nil {
						cs[j].ImageBase64 = img.DataURL
					}
				}
			}
			results[i], errs[i] = cs, err
		})
	}
	wg.Wait()
	found := []dto.BarcodeProduct{}
	failed := 0
	for i := range providers {
		if errs[i] != nil {
			failed++
			continue
		}
		for _, c := range results[i] {
			found = append(found, c.BarcodeProduct)
		}
	}
	if failed == len(providers) {
		return nil, fmt.Errorf("%w: all barcode sources failed", out.ErrUpstream)
	}
	return found, nil
}

// withHeader devuelve una copia del cliente que añade una cabecera.
func withHeader(c *http.Client, key, value string) *http.Client {
	cp := *c
	base := c.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	cp.Transport = headerRT{base: base, key: key, value: value}
	return &cp
}

type headerRT struct {
	base       http.RoundTripper
	key, value string
}

func (h headerRT) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set(h.key, h.value)
	return h.base.RoundTrip(r)
}

// getJSON descarga y decodifica la respuesta de una fuente.
func (l *Lookup) getJSON(ctx context.Context, f *webfetch.Fetcher, u string, dst any) error {
	body, _, err := f.Get(ctx, u, maxAPIResponse, "application/json")
	if err != nil {
		return err
	}
	return json.Unmarshal(body, dst)
}

func clean(s string, max int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f || r == ' ' }), " ")
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return strings.TrimSpace(s)
}

func newCandidate(name, desc, brand, model, image string) (candidate, bool) {
	c := candidate{BarcodeProduct: dto.BarcodeProduct{
		Name: clean(name, maxNameLen), Description: clean(desc, maxDescription),
		Manufacturer: clean(brand, maxShortFieldLen), ModelNumber: clean(model, maxShortFieldLen),
	}}
	if c.Name == "" {
		return c, false
	}
	if u, ok := webfetch.SafeURL(image); ok && u.Scheme == "https" {
		c.imageURL = u.String()
	}
	return c, true
}

// --- Fuentes -------------------------------------------------------------------

func (l *Lookup) upcItemDB(ctx context.Context, code string) ([]candidate, error) {
	var resp struct {
		Code  string `json:"code"`
		Items []struct {
			Title       string   `json:"title"`
			Description string   `json:"description"`
			Brand       string   `json:"brand"`
			Model       string   `json:"model"`
			Images      []string `json:"images"`
		} `json:"items"`
	}
	u := l.base(SourceUPCItemDB) + "/prod/trial/lookup?upc=" + url.QueryEscape(code)
	if err := l.getJSON(ctx, l.opts.API, u, &resp); err != nil {
		return nil, err
	}
	var out []candidate
	for _, it := range resp.Items {
		img := ""
		if len(it.Images) > 0 {
			img = it.Images[0]
		}
		if c, ok := newCandidate(it.Title, it.Description, it.Brand, it.Model, img); ok {
			out = append(out, c)
		}
		if len(out) == maxItemsPerAPI {
			break
		}
	}
	return out, nil
}

func (l *Lookup) barcodeSpider(ctx context.Context, code string) ([]candidate, error) {
	// El token va en cabecera; Fetcher.Get no admite cabeceras, así que se
	// usa una copia del cliente con un RoundTripper que la añade.
	f := &webfetch.Fetcher{Client: withHeader(l.opts.API.Client, "token", l.opts.SpiderToken), UserAgent: l.opts.API.UserAgent}
	var resp struct {
		ItemAttributes struct {
			Title       string `json:"title"`
			Description string `json:"description"`
			Brand       string `json:"brand"`
			Model       string `json:"model"`
			Image       string `json:"image"`
		} `json:"item_attributes"`
	}
	u := l.base(SourceBarcodeSpider) + "/v1/lookup?upc=" + url.QueryEscape(code)
	if err := l.getJSON(ctx, f, u, &resp); err != nil {
		return nil, err
	}
	a := resp.ItemAttributes
	if c, ok := newCandidate(a.Title, a.Description, a.Brand, a.Model, a.Image); ok {
		return []candidate{c}, nil
	}
	return nil, nil
}

func (l *Lookup) openFacts(source string) func(ctx context.Context, code string) ([]candidate, error) {
	return func(ctx context.Context, code string) ([]candidate, error) {
		ua := webfetch.DefaultUserAgent
		if c := clean(l.opts.OpenFactsContact, 128); c != "" {
			ua = "BravoHome/1.0 (" + c + ")"
		}
		f := &webfetch.Fetcher{Client: l.opts.API.Client, UserAgent: ua}
		var resp struct {
			Status  int `json:"status"`
			Product struct {
				ProductName   string `json:"product_name"`
				GenericName   string `json:"generic_name"`
				Brands        string `json:"brands"`
				ImageFrontURL string `json:"image_front_url"`
				ImageURL      string `json:"image_url"`
			} `json:"product"`
		}
		u := l.base(source) + "/api/v2/product/" + url.PathEscape(code) + ".json"
		if err := l.getJSON(ctx, f, u, &resp); err != nil {
			// Open*Facts responde 404 cuando no conoce el producto.
			var se *webfetch.StatusError
			if errors.As(err, &se) && se.Code == http.StatusNotFound {
				return nil, nil
			}
			return nil, err
		}
		if resp.Status != 1 {
			return nil, nil
		}
		p := resp.Product
		img := p.ImageFrontURL
		if img == "" {
			img = p.ImageURL
		}
		brand, _, _ := strings.Cut(p.Brands, ",")
		if c, ok := newCandidate(p.ProductName, p.GenericName, brand, "", img); ok {
			return []candidate{c}, nil
		}
		return nil, nil
	}
}
