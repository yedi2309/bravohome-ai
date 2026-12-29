package ai

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Plazos y límites de la búsqueda de foto.
const (
	DefaultTimeout     = 180 * time.Second
	imageSearchTimeout = 12 * time.Second
	maxImagePages      = 8
	// imageWorkers es cuántas descargas de la búsqueda de foto van a la vez.
	imageWorkers = 6
)

// Options configura el enriquecedor (BRAVOHOME_AI_*).
type Options struct {
	GeminiKey     string
	VisionKey     string
	Model         string
	Country       string
	Currency      string
	PreferredShop string
	// GeminiURL y VisionURL permiten apuntar a servidores falsos en tests.
	GeminiURL string
	VisionURL string
	// API es el cliente hacia Google, con BRAVOHOME_AI_TIMEOUT.
	API *http.Client
	// Web descarga fotos y páginas de terceros con la guardia SSRF.
	Web *webfetch.Fetcher
	Now func() time.Time
}

// Enricher implementa out.AIEnricher.
type Enricher struct {
	opts Options
}

var _ out.AIEnricher = (*Enricher)(nil)

// NewEnricher crea el adaptador. Sin GeminiKey queda deshabilitado.
func NewEnricher(o Options) *Enricher {
	if o.GeminiURL == "" {
		o.GeminiURL = DefaultGeminiURL
	}
	if o.VisionURL == "" {
		o.VisionURL = DefaultVisionURL
	}
	if o.Model == "" {
		o.Model = "gemini-3.8-flash"
	}
	if o.API == nil {
		o.API = &http.Client{Timeout: DefaultTimeout}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Enricher{opts: o}
}

// Enabled indica si hay clave de Gemini.
func (e *Enricher) Enabled() bool { return e.opts.GeminiKey != "" }

func (e *Enricher) currency(requested string) string {
	if c := strings.ToUpper(strings.TrimSpace(requested)); isCurrencyCode(c) {
		return c
	}
	if c := strings.ToUpper(strings.TrimSpace(e.opts.Currency)); isCurrencyCode(c) {
		return c
	}
	return "USD"
}

// LookupByText propone una ficha a partir de la descripción del usuario.
func (e *Enricher) LookupByText(ctx context.Context, cmd dto.AILookupCmd) (dto.ProductSuggestion, error) {
	return e.enrich(ctx, cmd.Prompt, cmd.Currency, cmd.ExistingTags, cmd.Language, nil)
}

// enrich llama a Gemini, normaliza la ficha y busca una foto.
func (e *Enricher) enrich(ctx context.Context, userPrompt, currency string, tags []string, lang string, extraSources []string) (dto.ProductSuggestion, error) {
	cur := e.currency(currency)
	prompt := buildPrompt(promptInput{
		Today: e.opts.Now(), UserPrompt: userPrompt, Country: e.opts.Country, Currency: cur,
		PreferredShop: e.opts.PreferredShop, ExistingTags: tags, Language: lang,
	})
	res, err := e.generate(ctx, prompt)
	if err != nil {
		return dto.ProductSuggestion{}, err
	}
	p, err := parseProduct(res.text, tags, cur)
	if err != nil {
		return dto.ProductSuggestion{}, err
	}
	// Las páginas para buscar foto: la del precio, las de producto y las
	// fuentes de Google Search, sin repetir.
	var pages []string
	if p.product.Price != nil && p.product.Price.URL != "" {
		pages = append(pages, p.product.Price.URL)
	}
	pages = append(pages, p.pageURLs...)
	pages = append(pages, res.sources...)
	pages = append(pages, extraSources...)
	pages = safeURLs(pages, maxImagePages)
	p.product.Sources = safeURLs(pages, maxSources)
	p.product.Image = e.findImage(ctx, p.imageURLs, pages)
	return p.product, nil
}

// findImage prueba primero las URLs directas y después las imágenes que
// declaran las páginas (og:image, twitter:image, landingImage). Cada
// descarga pasa por la guardia SSRF: un destino interno se bloquea, se
// audita y se prueba el siguiente candidato. No encontrar foto no es un
// error.
func (e *Enricher) findImage(ctx context.Context, direct, pages []string) *dto.AIImage {
	return findImage(ctx, e.opts.Web, direct, pages)
}

// findImage es la búsqueda de foto común a todos los proveedores en la nube.
func findImage(ctx context.Context, web *webfetch.Fetcher, direct, pages []string) *dto.AIImage {
	if web == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, imageSearchTimeout)
	defer cancel()

	// Cada candidato es una foto directa o una página de la que sacar fotos.
	// Se descargan a la vez, pero gana el primero de la lista que funcione:
	// la foto que propuso el modelo y luego la página del precio.
	var tried sync.Map
	fetch := func(u string) *dto.AIImage {
		if _, dup := tried.LoadOrStore(u, true); dup {
			return nil
		}
		img, err := web.Image(ctx, u)
		if err != nil {
			return nil
		}
		return img
	}
	var tasks []func() *dto.AIImage
	for _, u := range direct {
		tasks = append(tasks, func() *dto.AIImage { return fetch(u) })
	}
	for _, page := range pages {
		tasks = append(tasks, func() *dto.AIImage {
			imgs, err := web.PageImages(ctx, page)
			if err != nil {
				return nil
			}
			for _, u := range imgs {
				if img := fetch(u); img != nil {
					img.Source = page
					return img
				}
			}
			return nil
		})
	}
	return firstInOrder(ctx, tasks, imageWorkers)
}

// firstInOrder ejecuta tasks con como mucho workers a la vez y devuelve el
// primer resultado no nulo según el orden de la lista, sin esperar a los
// candidatos posteriores. Si vence el plazo, devuelve el mejor que haya.
func firstInOrder(ctx context.Context, tasks []func() *dto.AIImage, workers int) *dto.AIImage {
	type result struct {
		i   int
		img *dto.AIImage
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan result, len(tasks))
	sem := make(chan struct{}, workers)
	go func() {
		for i, task := range tasks {
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			go func() {
				defer func() { <-sem }()
				results <- result{i, task()}
			}()
		}
	}()
	done := make([]bool, len(tasks))
	found := make([]*dto.AIImage, len(tasks))
	// best devuelve el primer resultado según el orden. Sin final (deadline),
	// un candidato aún pendiente bloquea a los siguientes; con final, se
	// salta.
	best := func(final bool) (*dto.AIImage, bool) {
		for i := range tasks {
			if found[i] != nil {
				return found[i], true
			}
			if !done[i] && !final {
				return nil, false
			}
		}
		return nil, true
	}
	for range tasks {
		select {
		case r := <-results:
			done[r.i], found[r.i] = true, r.img
			if img, ok := best(false); ok {
				return img
			}
		case <-ctx.Done():
			img, _ := best(true)
			return img
		}
	}
	img, _ := best(true)
	return img
}

// LookupByPicture identifica la foto con Cloud Vision y enriquece el
// resultado con Gemini. Sin coincidencias devuelve out.ErrNoMatch; si Vision
// funcionó pero Gemini no, devuelve lo que identificó Vision con Warning.
func (e *Enricher) LookupByPicture(ctx context.Context, cmd dto.PictureLookupCmd) (dto.PictureSuggestion, error) {
	vs, err := e.annotate(ctx, cmd.Image)
	if err != nil {
		return dto.PictureSuggestion{}, err
	}
	if vs.bestGuess == "" && len(vs.entities) == 0 {
		return dto.PictureSuggestion{}, out.ErrNoMatch
	}
	summary := dto.VisionSummary{BestGuess: vs.bestGuess, Entities: vs.entities, Pages: vs.pages}

	var b strings.Builder
	b.WriteString("Photo identified by an image search.")
	if vs.bestGuess != "" {
		b.WriteString(" Best guess: " + vs.bestGuess + ".")
	}
	if len(vs.entities) > 0 {
		b.WriteString(" Related: " + strings.Join(vs.entities, ", ") + ".")
	}
	if len(vs.pages) > 0 {
		b.WriteString(" Pages with this photo: " + strings.Join(vs.pages, " ") + ".")
	}
	p, err := e.enrich(ctx, b.String(), cmd.Currency, cmd.ExistingTags, cmd.Language, vs.pages)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return dto.PictureSuggestion{}, err
		}
		name := vs.bestGuess
		if name == "" {
			name = vs.entities[0]
		}
		return dto.PictureSuggestion{
			ProductSuggestion: dto.ProductSuggestion{
				Name: truncateRunes(name, maxNameLen), Tags: []string{}, Sources: vs.pages,
				Image: e.findImage(ctx, nil, vs.pages),
			},
			Vision:  summary,
			Warning: "The photo was identified, but the AI could not complete the product details.",
		}, nil
	}
	return dto.PictureSuggestion{ProductSuggestion: p, Vision: summary}, nil
}
