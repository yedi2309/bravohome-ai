package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Valores por defecto de OpenAI.
const (
	DefaultOpenAIURL   = "https://api.openai.com"
	DefaultOpenAIModel = "gpt-5-mini"
)

// OpenAIOptions configura OpenAI con la clave del usuario.
type OpenAIOptions struct {
	APIKey string
	Model  string
	// BaseURL permite apuntar a un servidor falso en tests.
	BaseURL string
	// API es el cliente HTTP con la guardia SSRF publicOnly.
	API *http.Client
}

// openaiGen llama a POST /v1/responses con la herramienta web_search.
type openaiGen struct {
	opts OpenAIOptions
}

// NewOpenAIEnricher crea el proveedor OpenAI. Sin clave queda deshabilitado.
func NewOpenAIEnricher(o OpenAIOptions, common LLMOptions) *LLMEnricher {
	common.searchHint = "web search"
	if o.APIKey == "" {
		return newLLMEnricher(nil, common)
	}
	if o.Model == "" {
		o.Model = DefaultOpenAIModel
	}
	if o.BaseURL == "" {
		o.BaseURL = DefaultOpenAIURL
	}
	if o.API == nil {
		o.API = &http.Client{Timeout: DefaultTimeout}
	}
	return newLLMEnricher(openaiGen{opts: o}, common)
}

type openaiContent struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
}

type openaiRequest struct {
	Model string `json:"model"`
	Input []struct {
		Role    string          `json:"role"`
		Content []openaiContent `json:"content"`
	} `json:"input"`
	Tools []map[string]any `json:"tools"`
}

type openaiResponse struct {
	Status string `json:"status"`
	Output []struct {
		Type    string `json:"type"`
		Content []struct {
			Type        string `json:"type"`
			Text        string `json:"text"`
			Annotations []struct {
				Type string `json:"type"`
				URL  string `json:"url"`
			} `json:"annotations"`
		} `json:"content"`
	} `json:"output"`
}

// generate envía el prompt (y la foto como data URL) a OpenAI. La clave va
// en Authorization y nunca en la URL; los errores del proveedor se
// devuelven como out.ErrUpstream sin su cuerpo.
func (g openaiGen) generate(ctx context.Context, prompt string, img *photo) (genResult, error) {
	var req openaiRequest
	req.Model = g.opts.Model
	content := []openaiContent{{Type: "input_text", Text: prompt}}
	if img != nil {
		content = append(content, openaiContent{
			Type: "input_image", ImageURL: "data:" + img.mime + ";base64," + base64.StdEncoding.EncodeToString(img.data),
		})
	}
	req.Input = append(req.Input, struct {
		Role    string          `json:"role"`
		Content []openaiContent `json:"content"`
	}{Role: "user", Content: content})
	req.Tools = []map[string]any{{"type": "web_search"}}
	body, err := json.Marshal(req)
	if err != nil {
		return genResult{}, err
	}
	endpoint := strings.TrimRight(g.opts.BaseURL, "/") + "/v1/responses"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return genResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+g.opts.APIKey)
	resp, err := g.opts.API.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return genResult{}, ctx.Err()
		}
		return genResult{}, fmt.Errorf("%w: openai unreachable", out.ErrUpstream)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponse+1))
	if err != nil || len(data) > maxAPIResponse {
		return genResult{}, fmt.Errorf("%w: unreadable response", out.ErrUpstream)
	}
	if resp.StatusCode != http.StatusOK {
		return genResult{}, fmt.Errorf("%w: openai status %d", out.ErrUpstream, resp.StatusCode)
	}
	var r openaiResponse
	if err := json.Unmarshal(data, &r); err != nil {
		return genResult{}, fmt.Errorf("%w: malformed response", out.ErrUpstream)
	}
	if r.Status != "" && r.Status != "completed" {
		return genResult{}, fmt.Errorf("%w: openai status %q", out.ErrUpstream, r.Status)
	}
	var res genResult
	var text strings.Builder
	for _, o := range r.Output {
		if o.Type != "message" {
			continue
		}
		for _, c := range o.Content {
			if c.Type != "output_text" {
				continue
			}
			text.WriteString(c.Text)
			for _, a := range c.Annotations {
				if a.Type == "url_citation" && a.URL != "" {
					res.sources = append(res.sources, a.URL)
				}
			}
		}
	}
	res.text = text.String()
	return res, nil
}
