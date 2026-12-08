package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Endpoints de Google.
const (
	DefaultGeminiURL = "https://generativelanguage.googleapis.com"
	DefaultVisionURL = "https://vision.googleapis.com"
	maxAPIResponse   = 4 << 20
)

// postJSON envía body a endpoint con la clave en la cabecera
// x-goog-api-key (nunca en la URL, que acabaría en logs) y decodifica la
// respuesta en dst. Un estado distinto de 200 es out.ErrUpstream sin el
// cuerpo, que puede contener eco de datos.
func postJSON(ctx context.Context, client *http.Client, endpoint, key string, body, dst any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", key)
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: request failed", out.ErrUpstream)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponse+1))
	if err != nil || len(data) > maxAPIResponse {
		return fmt.Errorf("%w: unreadable response", out.ErrUpstream)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status %d", out.ErrUpstream, resp.StatusCode)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("%w: malformed response", out.ErrUpstream)
	}
	return nil
}

// --- Gemini ------------------------------------------------------------------

type geminiRequest struct {
	Contents         []geminiContent  `json:"contents"`
	Tools            []map[string]any `json:"tools"`
	GenerationConfig struct {
		Temperature float64 `json:"temperature"`
	} `json:"generationConfig"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text,omitempty"`
}

type geminiResponse struct {
	Candidates []struct {
		Content           geminiContent `json:"content"`
		FinishReason      string        `json:"finishReason"`
		GroundingMetadata struct {
			GroundingChunks []struct {
				Web struct {
					URI   string `json:"uri"`
					Title string `json:"title"`
				} `json:"web"`
			} `json:"groundingChunks"`
		} `json:"groundingMetadata"`
	} `json:"candidates"`
	PromptFeedback struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
}

// geminiResult es el texto generado y las fuentes de Google Search.
type geminiResult struct {
	text    string
	sources []string
}

// generate llama a models/{model}:generateContent con google_search y
// temperatura 0,2.
func (e *Enricher) generate(ctx context.Context, prompt string) (geminiResult, error) {
	var req geminiRequest
	req.Contents = []geminiContent{{Role: "user", Parts: []geminiPart{{Text: prompt}}}}
	req.Tools = []map[string]any{{"google_search": map[string]any{}}}
	req.GenerationConfig.Temperature = 0.2
	endpoint := strings.TrimRight(e.opts.GeminiURL, "/") + "/v1beta/models/" + url.PathEscape(e.opts.Model) + ":generateContent"
	var resp geminiResponse
	if err := postJSON(ctx, e.opts.API, endpoint, e.opts.GeminiKey, req, &resp); err != nil {
		return geminiResult{}, err
	}
	if resp.PromptFeedback.BlockReason != "" || len(resp.Candidates) == 0 {
		return geminiResult{}, fmt.Errorf("%w: no candidates", out.ErrUpstream)
	}
	c := resp.Candidates[0]
	var b strings.Builder
	for _, p := range c.Content.Parts {
		b.WriteString(p.Text)
	}
	res := geminiResult{text: b.String()}
	for _, g := range c.GroundingMetadata.GroundingChunks {
		res.sources = append(res.sources, g.Web.URI)
	}
	return res, nil
}

// --- Cloud Vision --------------------------------------------------------------

type visionRequest struct {
	Requests []struct {
		Image struct {
			Content string `json:"content"`
		} `json:"image"`
		Features []visionFeature `json:"features"`
	} `json:"requests"`
}

type visionFeature struct {
	Type       string `json:"type"`
	MaxResults int    `json:"maxResults"`
}

type visionResponse struct {
	Responses []struct {
		WebDetection struct {
			BestGuessLabels []struct {
				Label string `json:"label"`
			} `json:"bestGuessLabels"`
			WebEntities []struct {
				Description string  `json:"description"`
				Score       float64 `json:"score"`
			} `json:"webEntities"`
			PagesWithMatchingImages []struct {
				URL string `json:"url"`
			} `json:"pagesWithMatchingImages"`
		} `json:"webDetection"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	} `json:"responses"`
}

// Límites del resumen de Vision (secuencia 2 de la especificación).
const (
	maxVisionEntities = 8
	maxVisionPages    = 5
)

// visionSummary son los datos de Vision ya limpios.
type visionSummary struct {
	bestGuess string
	entities  []string
	pages     []string
}

// annotate envía la foto a images:annotate con WEB_DETECTION.
func (e *Enricher) annotate(ctx context.Context, image []byte) (visionSummary, error) {
	var req visionRequest
	req.Requests = make([]struct {
		Image struct {
			Content string `json:"content"`
		} `json:"image"`
		Features []visionFeature `json:"features"`
	}, 1)
	req.Requests[0].Image.Content = base64.StdEncoding.EncodeToString(image)
	req.Requests[0].Features = []visionFeature{{Type: "WEB_DETECTION", MaxResults: 10}}
	key := e.opts.VisionKey
	if key == "" {
		key = e.opts.GeminiKey
	}
	var resp visionResponse
	endpoint := strings.TrimRight(e.opts.VisionURL, "/") + "/v1/images:annotate"
	if err := postJSON(ctx, e.opts.API, endpoint, key, req, &resp); err != nil {
		return visionSummary{}, err
	}
	if len(resp.Responses) == 0 {
		return visionSummary{}, fmt.Errorf("%w: empty vision response", out.ErrUpstream)
	}
	r := resp.Responses[0]
	if r.Error != nil {
		return visionSummary{}, fmt.Errorf("%w: vision error", out.ErrUpstream)
	}
	var s visionSummary
	for _, l := range r.WebDetection.BestGuessLabels {
		if g := cleanText(l.Label, maxShortLen, false); g != "" {
			s.bestGuess = g
			break
		}
	}
	for _, ent := range r.WebDetection.WebEntities {
		if d := cleanText(ent.Description, maxTagLen*2, false); d != "" {
			s.entities = append(s.entities, d)
			if len(s.entities) == maxVisionEntities {
				break
			}
		}
	}
	var pages []string
	for _, p := range r.WebDetection.PagesWithMatchingImages {
		pages = append(pages, p.URL)
	}
	s.pages = safeURLs(pages, maxVisionPages)
	return s, nil
}
