package ai

import (
	"net/http"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// FactoryOptions son los valores del servidor que comparten los proveedores
// que configura cada usuario (ADR-021).
type FactoryOptions struct {
	Country       string
	Currency      string
	PreferredShop string
	// API es el cliente hacia los proveedores, con la guardia SSRF publicOnly.
	API *http.Client
	// Web descarga fotos y páginas de terceros con la guardia SSRF.
	Web    *webfetch.Fetcher
	Images out.ImageProcessor
	// URLs de los proveedores; vacías = las oficiales (los tests las cambian).
	GeminiURL, VisionURL, AnthropicURL, OpenAIURL string
}

// Factory implementa out.AIEnricherFactory.
type Factory struct {
	opts FactoryOptions
}

var _ out.AIEnricherFactory = (*Factory)(nil)

// NewFactory crea la fábrica de proveedores por usuario.
func NewFactory(o FactoryOptions) *Factory { return &Factory{opts: o} }

// For crea el proveedor elegido con la clave del usuario. Con Gemini y clave
// de Cloud Vision se usa el flujo Vision + Gemini; sin Vision, Gemini mira
// la foto por sí mismo. Devuelve nil si el proveedor no existe o no hay clave.
func (f *Factory) For(cfg dto.AIProviderConfig) out.AIEnricher {
	if cfg.APIKey == "" {
		return nil
	}
	common := LLMOptions{
		Country: f.opts.Country, Currency: f.opts.Currency, PreferredShop: f.opts.PreferredShop,
		Web: f.opts.Web, Images: f.opts.Images,
	}
	switch cfg.Provider {
	case "gemini":
		g := Options{
			GeminiKey: cfg.APIKey, VisionKey: cfg.VisionKey, Model: cfg.Model,
			Country: f.opts.Country, Currency: f.opts.Currency, PreferredShop: f.opts.PreferredShop,
			GeminiURL: f.opts.GeminiURL, VisionURL: f.opts.VisionURL, API: f.opts.API, Web: f.opts.Web,
		}
		if cfg.VisionKey != "" {
			return NewEnricher(g)
		}
		return NewGeminiLLMEnricher(g, common)
	case "anthropic":
		return NewAnthropicEnricher(AnthropicOptions{
			APIKey: cfg.APIKey, Model: cfg.Model, BaseURL: f.opts.AnthropicURL, API: f.opts.API,
		}, common)
	case "openai":
		return NewOpenAIEnricher(OpenAIOptions{
			APIKey: cfg.APIKey, Model: cfg.Model, BaseURL: f.opts.OpenAIURL, API: f.opts.API,
		}, common)
	}
	return nil
}
