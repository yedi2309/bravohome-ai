// Package imagesearch implementa out.ImageSearch: busca fotos de producto
// por texto en las APIs públicas de Wikimedia (Wikipedia y Commons, sin
// clave) y, si se configura, en una instancia propia de SearXNG. Las fotos
// se descargan con la guardia SSRF y se devuelven como data URL: la persona
// elige una y nada se adjunta sin su confirmación.
package imagesearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Límites de la búsqueda.
const (
	DefaultTimeout = 12 * time.Second
	// MaxResults acota las fotos devueltas por búsqueda.
	MaxResults = 8
	// MaxCandidates acota las fotos descargadas: hay margen para preferir
	// las que encajan en los marcos de la SPA (rank.go).
	MaxCandidates = 12
	// MaxImageBytes acota cada foto: varias viajan en la misma respuesta.
	MaxImageBytes   = 2 << 20
	maxAPIResponse  = 1 << 20
	maxTitleLength  = 200
	thumbWidth      = 800
	perProviderHits = 6
)

// Proveedores.
const (
	ProviderWikipedia = "wikipedia"
	ProviderCommons   = "commons"
	ProviderSearXNG   = "searxng"
)

// Options configura el adaptador (BRAVOHOME_IMAGE_SEARCH_*).
type Options struct {
	// Wikimedia activa Wikipedia y Commons.
	Wikimedia bool
	// SearXNGURL es la URL base de una instancia propia con el formato json
	// activado; vacía la desactiva.
	SearXNGURL string
	// API consulta Wikimedia (guardia publicOnly); SearXNG consulta la
	// instancia configurada por el administrador (puede estar en la red
	// local); Images descarga las fotos encontradas (guardia publicOnly).
	API     *webfetch.Fetcher
	SearXNG *webfetch.Fetcher
	Images  *webfetch.Fetcher
	// WikipediaURL y CommonsURL sustituyen los endpoints en tests. La de
	// Wikipedia lleva %s para el idioma.
	WikipediaURL string
	CommonsURL   string
	Timeout      time.Duration
}

// Search implementa out.ImageSearch.
type Search struct {
	opts Options
}

var _ out.ImageSearch = (*Search)(nil)

// ErrBadURL indica una BRAVOHOME_IMAGE_SEARCH_SEARXNG_URL inválida.
var ErrBadURL = errors.New("imagesearch: SearXNG URL must be http(s) without credentials")

// New crea el adaptador y valida la URL de SearXNG.
func New(o Options) (*Search, error) {
	if o.Timeout <= 0 {
		o.Timeout = DefaultTimeout
	}
	if o.WikipediaURL == "" {
		o.WikipediaURL = "https://%s.wikipedia.org/w/api.php"
	}
	if o.CommonsURL == "" {
		o.CommonsURL = "https://commons.wikimedia.org/w/api.php"
	}
	if o.SearXNGURL != "" {
		u, ok := webfetch.SafeURL(o.SearXNGURL)
		if !ok {
			return nil, ErrBadURL
		}
		u.RawQuery, u.Fragment = "", ""
		o.SearXNGURL = strings.TrimRight(u.String(), "/")
	}
	return &Search{opts: o}, nil
}

// Enabled indica si hay algún proveedor activo.
func (s *Search) Enabled() bool { return s.opts.Wikimedia || s.opts.SearXNGURL != "" }

// hit es una foto encontrada antes de descargarla. urls son alternativas
// en orden de preferencia (la original y su miniatura).
type hit struct {
	urls     []string
	title    string
	source   string
	provider string
	license  string
}

type provider func(ctx context.Context, q, lang string) ([]hit, error)

// Search consulta los proveedores en paralelo, mezcla los resultados
// (Wikipedia primero, que acierta cuando el producto tiene artículo; luego
// SearXNG y Commons), quita duplicados, descarga hasta MaxCandidates fotos
// y devuelve las MaxResults que mejor encajan en los marcos.
func (s *Search) Search(ctx context.Context, cmd dto.ImageSearchCmd) ([]dto.ImageCandidate, error) {
	ctx, cancel := context.WithTimeout(ctx, s.opts.Timeout)
	defer cancel()
	q := strings.Join(strings.Fields(cmd.Query), " ")
	lang := wikiLang(cmd.Language)
	var providers []provider
	if s.opts.Wikimedia {
		providers = append(providers, s.wikipedia(lang))
		if lang != "en" {
			providers = append(providers, s.wikipedia("en"))
		}
	}
	if s.opts.SearXNGURL != "" {
		providers = append(providers, s.searxng)
	}
	if s.opts.Wikimedia {
		providers = append(providers, s.commons)
	}
	if len(providers) == 0 {
		return nil, fmt.Errorf("%w: no image providers", out.ErrUpstream)
	}
	results := make([][]hit, len(providers))
	errs := make([]error, len(providers))
	var wg sync.WaitGroup
	for i, p := range providers {
		wg.Go(func() { results[i], errs[i] = p(ctx, q, cmd.Language) })
	}
	wg.Wait()
	if !slices.ContainsFunc(errs, func(e error) bool { return e == nil }) {
		return nil, fmt.Errorf("%w: all image providers failed", out.ErrUpstream)
	}
	hits := merge(results, MaxCandidates)
	return s.download(ctx, hits), nil
}

// merge concatena los resultados en orden, descarta URLs repetidas y se
// queda con las primeras limit fotos.
func merge(results [][]hit, limit int) []hit {
	seen := map[string]bool{}
	var hits []hit
	for _, rs := range results {
		for _, h := range rs {
			var urls []string
			for _, u := range h.urls {
				if _, ok := webfetch.SafeURL(u); ok && !seen[u] {
					seen[u] = true
					urls = append(urls, u)
				}
			}
			if len(urls) == 0 {
				continue
			}
			h.urls = urls
			hits = append(hits, h)
			if len(hits) >= limit {
				return hits
			}
		}
	}
	return hits
}

// download baja las fotos en paralelo; la primera URL válida de cada una
// gana y las que fallan se omiten. Devuelve como mucho MaxResults, primero
// las que encajan en los marcos de la SPA (rankByFit).
func (s *Search) download(ctx context.Context, hits []hit) []dto.ImageCandidate {
	got := make([]*ranked, len(hits))
	var wg sync.WaitGroup
	for i, h := range hits {
		wg.Go(func() {
			for _, u := range h.urls {
				img, err := s.opts.Images.ImageLimit(ctx, u, MaxImageBytes)
				if err != nil {
					continue
				}
				got[i] = &ranked{
					candidate: dto.ImageCandidate{
						ImageBase64: img.DataURL, Title: clip(h.title, maxTitleLength),
						Source: h.source, Provider: h.provider, License: clip(h.license, 64),
					},
					bucket: fitBucket(dataURLSize(img.DataURL)),
				}
				return
			}
		})
	}
	wg.Wait()
	var rs []ranked
	for _, c := range got {
		if c != nil {
			rs = append(rs, *c)
		}
	}
	rankByFit(rs)
	res := []dto.ImageCandidate{}
	for _, r := range rs[:min(len(rs), MaxResults)] {
		res = append(res, r.candidate)
	}
	return res
}

// getJSON descarga y decodifica una respuesta JSON acotada.
func getJSON(ctx context.Context, f *webfetch.Fetcher, raw string, v any) error {
	body, _, err := f.Get(ctx, raw, maxAPIResponse, "application/json")
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("%w: invalid json", webfetch.ErrRejected)
	}
	return nil
}

// wikiPage es una página de la API de MediaWiki (formatversion=2).
type wikiPage struct {
	Title     string `json:"title"`
	Index     int    `json:"index"`
	FullURL   string `json:"fullurl"`
	Thumbnail *struct {
		Source string `json:"source"`
	} `json:"thumbnail"`
	ImageInfo []struct {
		ThumbURL       string `json:"thumburl"`
		URL            string `json:"url"`
		DescriptionURL string `json:"descriptionurl"`
		ExtMetadata    map[string]struct {
			Value string `json:"value"`
		} `json:"extmetadata"`
	} `json:"imageinfo"`
}

type wikiResponse struct {
	Query struct {
		Pages []wikiPage `json:"pages"`
	} `json:"query"`
}

// pages ordena las páginas por su posición en la búsqueda.
func (r *wikiResponse) pages() []wikiPage {
	ps := r.Query.Pages
	slices.SortStableFunc(ps, func(a, b wikiPage) int { return a.Index - b.Index })
	return ps
}

// wikipedia busca artículos y devuelve su imagen principal (pageimages).
func (s *Search) wikipedia(lang string) provider {
	return func(ctx context.Context, q, _ string) ([]hit, error) {
		v := url.Values{
			"action": {"query"}, "format": {"json"}, "formatversion": {"2"},
			"generator": {"search"}, "gsrsearch": {q}, "gsrnamespace": {"0"}, "gsrlimit": {"3"},
			"prop": {"pageimages|info"}, "inprop": {"url"},
			"piprop": {"thumbnail"}, "pithumbsize": {fmt.Sprint(thumbWidth)},
		}
		var r wikiResponse
		if err := getJSON(ctx, s.opts.API, fmt.Sprintf(s.opts.WikipediaURL, lang)+"?"+v.Encode(), &r); err != nil {
			return nil, err
		}
		var hits []hit
		for _, p := range r.pages() {
			if p.Thumbnail == nil || isIcon(p.Thumbnail.Source) {
				continue
			}
			hits = append(hits, hit{
				urls: []string{p.Thumbnail.Source}, title: p.Title, source: p.FullURL,
				provider: ProviderWikipedia,
			})
		}
		return hits, nil
	}
}

// commons busca ficheros de imagen raster en Wikimedia Commons.
func (s *Search) commons(ctx context.Context, q, _ string) ([]hit, error) {
	v := url.Values{
		"action": {"query"}, "format": {"json"}, "formatversion": {"2"},
		"generator": {"search"}, "gsrsearch": {q + " filetype:bitmap"}, "gsrnamespace": {"6"},
		"gsrlimit": {fmt.Sprint(perProviderHits)}, "prop": {"imageinfo"},
		"iiprop": {"url|extmetadata"}, "iiurlwidth": {fmt.Sprint(thumbWidth)}, "iiextmetadatafilter": {"LicenseShortName"},
	}
	var r wikiResponse
	if err := getJSON(ctx, s.opts.API, s.opts.CommonsURL+"?"+v.Encode(), &r); err != nil {
		return nil, err
	}
	var hits []hit
	for _, p := range r.pages() {
		if len(p.ImageInfo) == 0 {
			continue
		}
		ii := p.ImageInfo[0]
		hits = append(hits, hit{
			urls:  nonEmpty(ii.ThumbURL, ii.URL),
			title: cleanFileTitle(p.Title), source: ii.DescriptionURL, provider: ProviderCommons,
			license: ii.ExtMetadata["LicenseShortName"].Value,
		})
	}
	return hits, nil
}

type searxResponse struct {
	Results []struct {
		URL          string `json:"url"`
		Title        string `json:"title"`
		ImgSrc       string `json:"img_src"`
		ThumbnailSrc string `json:"thumbnail_src"`
	} `json:"results"`
}

// searxng consulta la categoría de imágenes de la instancia configurada.
func (s *Search) searxng(ctx context.Context, q, lang string) ([]hit, error) {
	v := url.Values{"q": {q}, "format": {"json"}, "categories": {"images"}, "safesearch": {"1"}}
	if lang != "" {
		v.Set("language", lang)
	}
	var r searxResponse
	if err := getJSON(ctx, s.opts.SearXNG, s.opts.SearXNGURL+"/search?"+v.Encode(), &r); err != nil {
		return nil, err
	}
	var hits []hit
	for _, x := range r.Results {
		if len(hits) >= perProviderHits {
			break
		}
		hits = append(hits, hit{
			urls:  nonEmpty(absURL(x.ImgSrc), absURL(x.ThumbnailSrc)),
			title: x.Title, source: absURL(x.URL), provider: ProviderSearXNG,
		})
	}
	return hits, nil
}

// wikiLang reduce una etiqueta BCP 47 ("es-ES") al subdominio de
// Wikipedia ("es"); cualquier otra cosa se trata como inglés.
func wikiLang(tag string) string {
	base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
	if len(base) < 2 || len(base) > 3 {
		return "en"
	}
	for _, r := range base {
		if r < 'a' || r > 'z' {
			return "en"
		}
	}
	return base
}

// absURL completa las URL relativas al protocolo ("//host/x.jpg").
func absURL(u string) string {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	return u
}

// isIcon descarta logotipos e iconos en SVG convertidos a PNG.
func isIcon(u string) bool { return strings.Contains(strings.ToLower(u), ".svg") }

func nonEmpty(vs ...string) []string {
	var r []string
	for _, v := range vs {
		if v != "" {
			r = append(r, v)
		}
	}
	return r
}

// cleanFileTitle quita "File:" y la extensión de un título de Commons.
func cleanFileTitle(t string) string {
	t = strings.TrimPrefix(t, "File:")
	if i := strings.LastIndexByte(t, '.'); i > 0 {
		t = t[:i]
	}
	return t
}

func clip(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n])
	}
	return string(r)
}
