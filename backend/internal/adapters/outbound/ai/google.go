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
		return fmt.Errorf("%w: status %d%s", out.ErrUpstream, resp.StatusCode, googleErrorReason(data))
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("%w: malformed response", out.ErrUpstream)
	}
	return nil
}

// googleErrorReason extrae del error de Google solo los identificadores que
// explican el fallo (estado, motivo y cuota superada) para el log del
// servidor. El mensaje libre no se copia: puede llevar eco de datos. Nunca
// llega al cliente, que recibe el 502 genérico (ADR-015).
func googleErrorReason(data []byte) string {
	var e struct {
		Error struct {
			Status  string `json:"status"`
			Details []struct {
				Reason     string `json:"reason"`
				Violations []struct {
					QuotaID string `json:"quotaId"`
				} `json:"violations"`
			} `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &e) != nil {
		return ""
	}
	var b strings.Builder
	add := func(label, v string) {
		if v = safeIdentifier(v); v != "" {
			b.WriteString(" " + label + "=" + v)
		}
	}
	add("status", e.Error.Status)
	for _, d := range e.Error.Details {
		add("reason", d.Reason)
		for _, v := range d.Violations {
			add("quota", v.QuotaID)
		}
	}
	return b.String()
}

// safeIdentifier acepta solo identificadores cortos ([A-Za-z0-9_.-]).
func safeIdentifier(v string) string {
	if len(v) > 100 {
		return ""
	}
	for _, r := range v {
		if !identifierRune(r) {
			return ""
		}
	}
	return v
}

func identifierRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	default:
		return r == '_' || r == '.' || r == '-'
	}
}

// --- Gemini ------------------------------------------------------------------

type geminiRequest struct {
	Contents         []geminiContent  `json:"contents"`
	Tools            []map[string]any `json:"tools"`
	GenerationConfig struct {
		Temperature    float64         `json:"temperature"`
		ThinkingConfig *geminiThinking `json:"thinkingConfig,omitempty"`
	} `json:"generationConfig"`
}

// geminiThinking limita el razonamiento de Gemini 3: rellenar una ficha no
// necesita razonar a fondo y el nivel alto (el predeterminado) multiplica
// el tiempo de respuesta.
type geminiThinking struct {
	ThinkingLevel string `json:"thinkingLevel"`
}

// geminiThinkingFor devuelve el nivel de razonamiento para el modelo. Solo
// los modelos Gemini 3 aceptan thinkingLevel; a los demás no se les envía.
func geminiThinkingFor(model string) *geminiThinking {
	if strings.HasPrefix(model, "gemini-3") {
		return &geminiThinking{ThinkingLevel: "low"}
	}
	return nil
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text       string      `json:"text,omitempty"`
	InlineData *geminiBlob `json:"inlineData,omitempty"`
}

// geminiBlob es una foto en línea (Gemini es multimodal: identifica la foto
// sin Cloud Vision cuando el usuario no tiene clave de Vision).
type geminiBlob struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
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
	return geminiGenerate(ctx, e.opts.API, e.opts.GeminiURL, e.opts.GeminiKey, e.opts.Model, prompt, nil)
}

// geminiGenerate es la llamada a generateContent, con foto opcional.
func geminiGenerate(ctx context.Context, client *http.Client, baseURL, key, model, prompt string, img *photo) (geminiResult, error) {
	var req geminiRequest
	parts := []geminiPart{{Text: prompt}}
	if img != nil {
		parts = append(parts, geminiPart{InlineData: &geminiBlob{MimeType: img.mime, Data: base64.StdEncoding.EncodeToString(img.data)}})
	}
	req.Contents = []geminiContent{{Role: "user", Parts: parts}}
	req.Tools = []map[string]any{{"google_search": map[string]any{}}}
	req.GenerationConfig.Temperature = 0.2
	req.GenerationConfig.ThinkingConfig = geminiThinkingFor(model)
	endpoint := strings.TrimRight(baseURL, "/") + "/v1beta/models/" + url.PathEscape(model) + ":generateContent"
	var resp geminiResponse
	if err := postJSON(ctx, client, endpoint, key, req, &resp); err != nil {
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
