package ai

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// photoMaxSide es el lado máximo de la foto que se envía a un modelo en la
// nube: los modelos de visión reescalan por debajo de ~1600 px, así que una
// foto mayor solo encarece la petición.
const photoMaxSide = 1568

// pictureTask sustituye a la descripción del usuario cuando lo que llega es
// una foto: el resto del prompt (precio, tienda, etiquetas, JSON) es el mismo.
const pictureTask = "A photo of the item is attached. Identify the exact product shown in it, " +
	"reading any brand, model or text printed on it."

// photo es una imagen lista para enviar al modelo.
type photo struct {
	data []byte
	mime string
}

// genResult es el texto generado y las fuentes web que citó el modelo.
type genResult struct {
	text    string
	sources []string
}

// generator es un modelo multimodal con búsqueda web (Gemini, Claude u
// OpenAI). img es nil en las búsquedas por texto.
type generator interface {
	generate(ctx context.Context, prompt string, img *photo) (genResult, error)
}

// LLMOptions son los valores comunes a todos los proveedores en la nube.
type LLMOptions struct {
	Country       string
	Currency      string
	PreferredShop string
	// Web descarga fotos y páginas de terceros con la guardia SSRF.
	Web *webfetch.Fetcher
	// Images reduce la foto antes de enviarla (opcional).
	Images out.ImageProcessor
	Now    func() time.Time
	// searchHint sustituye "Google Search" en el prompt para los modelos
	// cuya herramienta de búsqueda no es la de Google.
	searchHint string
}

// LLMEnricher implementa out.AIEnricher sobre un modelo multimodal que
// identifica la foto por sí mismo (sin Cloud Vision). Usa el mismo prompt,
// el mismo parseo estricto y la misma búsqueda de foto que el adaptador de
// Gemini: la IA solo propone y la persona revisa (OWASP LLM01/LLM05).
type LLMEnricher struct {
	gen  generator
	opts LLMOptions
}

var _ out.AIEnricher = (*LLMEnricher)(nil)

func newLLMEnricher(gen generator, o LLMOptions) *LLMEnricher {
	if o.Now == nil {
		o.Now = time.Now
	}
	return &LLMEnricher{gen: gen, opts: o}
}

// Enabled es true: el proveedor solo se crea con una clave.
func (e *LLMEnricher) Enabled() bool { return e.gen != nil }

func (e *LLMEnricher) currency(requested string) string {
	if c := strings.ToUpper(strings.TrimSpace(requested)); isCurrencyCode(c) {
		return c
	}
	if c := strings.ToUpper(strings.TrimSpace(e.opts.Currency)); isCurrencyCode(c) {
		return c
	}
	return "EUR"
}

func (e *LLMEnricher) prompt(userPrompt, currency string, tags []string, lang string) string {
	p := buildPrompt(promptInput{
		Today: e.opts.Now(), UserPrompt: userPrompt, Country: e.opts.Country, Currency: currency,
		PreferredShop: e.opts.PreferredShop, ExistingTags: tags, Language: lang,
	})
	if e.opts.searchHint != "" {
		p = strings.ReplaceAll(p, "Google Search", e.opts.searchHint)
	}
	return p
}

// LookupByText propone una ficha a partir de la descripción del usuario.
func (e *LLMEnricher) LookupByText(ctx context.Context, cmd dto.AILookupCmd) (dto.ProductSuggestion, error) {
	cur := e.currency(cmd.Currency)
	return e.run(ctx, e.prompt(cmd.Prompt, cur, cmd.ExistingTags, cmd.Language), nil, cur, cmd.ExistingTags)
}

// LookupByPicture envía la foto al modelo, que la identifica y completa la
// ficha en una sola llamada. Una respuesta sin ficha válida es "sin
// coincidencias" (422), no un error del proveedor.
func (e *LLMEnricher) LookupByPicture(ctx context.Context, cmd dto.PictureLookupCmd) (dto.PictureSuggestion, error) {
	cur := e.currency(cmd.Currency)
	img := e.preparePhoto(cmd.Image, cmd.MimeType)
	p, err := e.run(ctx, e.prompt(pictureTask, cur, cmd.ExistingTags, cmd.Language), &img, cur, cmd.ExistingTags)
	if err != nil {
		if errors.Is(err, errInvalidResponse) {
			return dto.PictureSuggestion{}, out.ErrNoMatch
		}
		return dto.PictureSuggestion{}, err
	}
	return dto.PictureSuggestion{
		ProductSuggestion: p,
		Vision:            dto.VisionSummary{BestGuess: p.Name, Entities: p.Tags, Pages: p.Sources},
	}, nil
}

func (e *LLMEnricher) run(ctx context.Context, prompt string, img *photo, cur string, tags []string) (dto.ProductSuggestion, error) {
	res, err := e.gen.generate(ctx, prompt, img)
	if err != nil {
		return dto.ProductSuggestion{}, err
	}
	p, err := parseProduct(res.text, tags, cur)
	if err != nil {
		return dto.ProductSuggestion{}, err
	}
	var pages []string
	if p.product.Price != nil && p.product.Price.URL != "" {
		pages = append(pages, p.product.Price.URL)
	}
	pages = append(pages, p.pageURLs...)
	pages = append(pages, res.sources...)
	pages = safeURLs(pages, maxImagePages)
	p.product.Sources = safeURLs(pages, maxSources)
	p.product.Image = findImage(ctx, e.opts.Web, p.imageURLs, pages)
	return p.product, nil
}

// preparePhoto reduce la foto y la convierte a un formato que aceptan todos
// los proveedores (JPEG/PNG). Si no se puede procesar se envía tal cual.
func (e *LLMEnricher) preparePhoto(img []byte, mime string) photo {
	if e.opts.Images != nil {
		if small, m, err := e.opts.Images.Thumbnail(bytes.NewReader(img), mime, photoMaxSide, photoMaxSide); err == nil && len(small) > 0 {
			return photo{data: small, mime: orDefault(m, "image/jpeg")}
		}
	}
	return photo{data: img, mime: orDefault(mime, "image/jpeg")}
}

// --- Gemini sin Cloud Vision --------------------------------------------------

// geminiGen es Gemini con la foto en línea.
type geminiGen struct {
	opts Options
}

func (g geminiGen) generate(ctx context.Context, prompt string, img *photo) (genResult, error) {
	r, err := geminiGenerate(ctx, g.opts.API, g.opts.GeminiURL, g.opts.GeminiKey, g.opts.Model, prompt, img)
	return genResult(r), err
}

// NewGeminiLLMEnricher es Gemini identificando la foto por sí mismo, para
// quien no tiene clave de Cloud Vision.
func NewGeminiLLMEnricher(o Options, common LLMOptions) *LLMEnricher {
	n := NewEnricher(o)
	if n.opts.GeminiKey == "" {
		return newLLMEnricher(nil, common)
	}
	return newLLMEnricher(geminiGen{opts: n.opts}, common)
}
