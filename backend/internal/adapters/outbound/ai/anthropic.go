package ai

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Valores por defecto de Claude (Anthropic).
const (
	DefaultAnthropicModel = "claude-opus-5-5"
	anthropicMaxTokens    = 16000
	// anthropicWebSearches limita las búsquedas web por ficha (coste y plazo).
	anthropicWebSearches = 3
	// anthropicMaxResumes limita las reanudaciones tras pause_turn.
	anthropicMaxResumes = 3
)

// AnthropicOptions configura Claude con la clave del usuario.
type AnthropicOptions struct {
	APIKey string
	Model  string
	// BaseURL permite apuntar a un servidor falso en tests.
	BaseURL string
	// API es el cliente HTTP con la guardia SSRF publicOnly.
	API *http.Client
}

// anthropicGen llama a la API Messages con la búsqueda web de Anthropic.
type anthropicGen struct {
	client anthropic.Client
	model  string
}

// NewAnthropicEnricher crea el proveedor Claude. Sin clave queda deshabilitado.
func NewAnthropicEnricher(o AnthropicOptions, common LLMOptions) *LLMEnricher {
	common.searchHint = "web search"
	if o.APIKey == "" {
		return newLLMEnricher(nil, common)
	}
	if o.Model == "" {
		o.Model = DefaultAnthropicModel
	}
	opts := []option.RequestOption{option.WithAPIKey(o.APIKey), option.WithMaxRetries(1)}
	if o.API != nil {
		opts = append(opts, option.WithHTTPClient(o.API))
	}
	if o.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(o.BaseURL))
	}
	return newLLMEnricher(anthropicGen{client: anthropic.NewClient(opts...), model: o.Model}, common)
}

// generate envía el prompt (y la foto) a Claude. Los rechazos por política
// los resuelve el servidor con un modelo de respaldo (fallbacks "default");
// pause_turn se reanuda reenviando la respuesta tal cual. Los errores del
// proveedor se devuelven como out.ErrUpstream sin su cuerpo.
func (g anthropicGen) generate(ctx context.Context, prompt string, img *photo) (genResult, error) {
	blocks := []anthropic.BetaContentBlockParamUnion{}
	if img != nil {
		blocks = append(blocks, anthropic.NewBetaImageBlock(anthropic.BetaBase64ImageSourceParam{
			Data: base64.StdEncoding.EncodeToString(img.data), MediaType: anthropicMediaType(img.mime),
		}))
	}
	blocks = append(blocks, anthropic.NewBetaTextBlock(prompt))
	params := anthropic.BetaMessageNewParams{
		Model:     g.model,
		MaxTokens: anthropicMaxTokens,
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(blocks...)},
		Tools: []anthropic.BetaToolUnionParam{{OfWebSearchTool20260318: &anthropic.BetaWebSearchTool20260318Param{
			MaxUses: anthropic.Int(anthropicWebSearches),
		}}},
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortLow},
		Fallbacks:    anthropic.BetaFallbacksParamOfDefault(),
		Betas:        []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	}
	var msg *anthropic.BetaMessage
	for range anthropicMaxResumes + 1 {
		m, err := g.client.Beta.Messages.New(ctx, params)
		if err != nil {
			if ctx.Err() != nil {
				return genResult{}, ctx.Err()
			}
			var apiErr *anthropic.Error
			if errors.As(err, &apiErr) {
				return genResult{}, fmt.Errorf("%w: anthropic status %d", out.ErrUpstream, apiErr.StatusCode)
			}
			return genResult{}, fmt.Errorf("%w: anthropic unreachable", out.ErrUpstream)
		}
		msg = m
		if m.StopReason != anthropic.BetaStopReasonPauseTurn {
			break
		}
		params.Messages = append(params.Messages, m.ToParam())
	}
	switch msg.StopReason {
	case anthropic.BetaStopReasonPauseTurn:
		return genResult{}, fmt.Errorf("%w: anthropic turn still paused", out.ErrUpstream)
	case anthropic.BetaStopReasonRefusal:
		return genResult{}, fmt.Errorf("%w: anthropic refused the request", out.ErrUpstream)
	}
	var res genResult
	var text strings.Builder
	for _, block := range msg.Content {
		if b, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			text.WriteString(b.Text)
			for _, c := range b.Citations {
				if c.URL != "" {
					res.sources = append(res.sources, c.URL)
				}
			}
		}
	}
	res.text = text.String()
	return res, nil
}

// anthropicMediaType limita la foto a los tipos que acepta la API.
func anthropicMediaType(mime string) anthropic.BetaBase64ImageSourceMediaType {
	switch mime {
	case "image/png", "image/gif", "image/webp":
		return anthropic.BetaBase64ImageSourceMediaType(mime)
	default:
		return "image/jpeg"
	}
}
