package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Valores por defecto del proveedor local (variante Local-AI).
const (
	DefaultOllamaURL   = "http://ollama:11434"
	DefaultOllamaModel = "gemma4:e2b"
	// ollamaMaxSide es el lado máximo de la foto que se envía al modelo:
	// los modelos de visión pequeños reescalan a ~900 px, así que una foto
	// mayor solo añade tiempo de CPU.
	ollamaMaxSide = 1024
)

// localPromptTemplate es la plantilla para un modelo local sin acceso a
// Internet: identifica el producto pero no inventa precio ni URLs.
const localPromptTemplate = `You help catalogue items in a home inventory app. You have NO internet access.
${task}
Existing tags in the app: ${existingTags}.
Reuse existing tags (exact spelling) when they fit; only invent short new ones when needed.

Reply with ONLY one JSON object and nothing else:
{
  "name": "short product name, including brand and model if visible",
  "description": "1-3 sentences describing the item and its key features, max 900 characters",
  "manufacturer": "brand, or empty string if unknown",
  "modelNumber": "model / part number exactly as printed, or empty string if not visible",
  "tags": ["at least 3, at most 6 short tags"]
}
Do not guess a model number that is not visible. Do not include prices or URLs.`

const (
	localTextTask    = "The user describes an item: \"\"\"${userPrompt}\"\"\"\nIdentify the product from the description."
	localPictureTask = "Look at the photo and identify the product. Read any brand, model or text printed on it."
)

// ollamaSchema restringe la salida del modelo (structured outputs de Ollama).
var ollamaSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"name":         map[string]any{"type": "string"},
		"description":  map[string]any{"type": "string"},
		"manufacturer": map[string]any{"type": "string"},
		"modelNumber":  map[string]any{"type": "string"},
		"tags":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
	},
	"required": []string{"name", "description", "manufacturer", "modelNumber", "tags"},
}

// OllamaOptions configura el enriquecedor local (BRAVOHOME_AI_OLLAMA_*).
type OllamaOptions struct {
	// URL es la base de la API de Ollama (http://ollama:11434).
	URL   string
	Model string
	// API es el cliente hacia Ollama. Lo fija el operador, así que puede
	// estar en una red privada; la guardia sigue bloqueando metadatos cloud.
	API *http.Client
	// Images reduce la foto antes de enviarla (opcional).
	Images out.ImageProcessor
}

// OllamaEnricher implementa out.AIEnricher con un modelo de visión local
// servido por Ollama (gemma4:e2b por defecto). No busca en Internet: no
// propone precio, fuentes ni foto de catálogo; la persona revisa y completa
// la ficha en el formulario.
type OllamaEnricher struct {
	opts OllamaOptions
}

var _ out.AIEnricher = (*OllamaEnricher)(nil)

// NewOllamaEnricher crea el adaptador local.
func NewOllamaEnricher(o OllamaOptions) *OllamaEnricher {
	if o.URL == "" {
		o.URL = DefaultOllamaURL
	}
	if o.Model == "" {
		o.Model = DefaultOllamaModel
	}
	if o.API == nil {
		o.API = &http.Client{Timeout: DefaultTimeout}
	}
	return &OllamaEnricher{opts: o}
}

// Enabled es siempre true: el modelo local no necesita clave. Si Ollama no
// responde, la petición falla con out.ErrUpstream (502).
func (e *OllamaEnricher) Enabled() bool { return true }

// LookupByText propone una ficha a partir de la descripción del usuario.
func (e *OllamaEnricher) LookupByText(ctx context.Context, cmd dto.AILookupCmd) (dto.ProductSuggestion, error) {
	task := strings.ReplaceAll(localTextTask, "${userPrompt}", cleanDelimited(cmd.Prompt))
	text, err := e.chat(ctx, buildLocalPrompt(task, cmd.ExistingTags, cmd.Language), nil)
	if err != nil {
		return dto.ProductSuggestion{}, err
	}
	p, err := parseProduct(text, cmd.ExistingTags, "")
	if err != nil {
		return dto.ProductSuggestion{}, err
	}
	return localProduct(p), nil
}

// LookupByPicture identifica la foto con el modelo de visión local.
func (e *OllamaEnricher) LookupByPicture(ctx context.Context, cmd dto.PictureLookupCmd) (dto.PictureSuggestion, error) {
	img := e.prepareImage(cmd.Image, cmd.MimeType)
	text, err := e.chat(ctx, buildLocalPrompt(localPictureTask, cmd.ExistingTags, cmd.Language), [][]byte{img})
	if err != nil {
		return dto.PictureSuggestion{}, err
	}
	p, err := parseProduct(text, cmd.ExistingTags, "")
	if err != nil {
		if errors.Is(err, errInvalidResponse) {
			return dto.PictureSuggestion{}, out.ErrNoMatch
		}
		return dto.PictureSuggestion{}, err
	}
	prod := localProduct(p)
	return dto.PictureSuggestion{
		ProductSuggestion: prod,
		Vision:            dto.VisionSummary{BestGuess: prod.Name, Entities: prod.Tags, Pages: []string{}},
	}, nil
}

// localProduct descarta lo que un modelo sin Internet no puede saber: el
// precio y las URLs serían inventadas.
func localProduct(p parsed) dto.ProductSuggestion {
	prod := p.product
	prod.Price = nil
	prod.Image = nil
	prod.Sources = []string{}
	return prod
}

// buildLocalPrompt rellena la plantilla local con los mismos saneadores que
// el prompt de Gemini.
func buildLocalPrompt(task string, tags []string, lang string) string {
	existing := "(none)"
	if t := joinTags(tags); t != "" {
		existing = t
	}
	p := strings.NewReplacer("${task}", task, "${existingTags}", existing).Replace(localPromptTemplate)
	if l := cleanLanguage(lang); l != "" {
		p += "\nWrite the name, description and tags in this language: " + l + "."
	}
	return p
}

// prepareImage reduce la foto a ollamaMaxSide y la convierte a JPEG/PNG,
// que es lo que admite Ollama. Si no se puede procesar se envía tal cual.
func (e *OllamaEnricher) prepareImage(img []byte, mime string) []byte {
	if e.opts.Images == nil {
		return img
	}
	small, _, err := e.opts.Images.Thumbnail(bytes.NewReader(img), mime, ollamaMaxSide, ollamaMaxSide)
	if err != nil || len(small) == 0 {
		return img
	}
	return small
}

type ollamaMessage struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Images  []string `json:"images,omitempty"`
}

type ollamaRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Stream   bool            `json:"stream"`
	Think    bool            `json:"think"`
	Format   any             `json:"format"`
	Options  map[string]any  `json:"options"`
	// KeepAlive mantiene el modelo cargado entre peticiones seguidas.
	KeepAlive string `json:"keep_alive"`
}

type ollamaResponse struct {
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
	Done bool `json:"done"`
}

// chat llama a POST /api/chat sin streaming y con salida JSON restringida.
func (e *OllamaEnricher) chat(ctx context.Context, prompt string, images [][]byte) (string, error) {
	msg := ollamaMessage{Role: "user", Content: prompt}
	for _, img := range images {
		msg.Images = append(msg.Images, base64.StdEncoding.EncodeToString(img))
	}
	body, err := json.Marshal(ollamaRequest{
		Model: e.opts.Model, Messages: []ollamaMessage{msg}, Stream: false, Think: false,
		Format: ollamaSchema, Options: map[string]any{"temperature": 0.2}, KeepAlive: (30 * time.Minute).String(),
	})
	if err != nil {
		return "", err
	}
	endpoint := strings.TrimRight(e.opts.URL, "/") + "/api/chat"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.opts.API.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("%w: local model unreachable", out.ErrUpstream)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponse+1))
	if err != nil || len(data) > maxAPIResponse {
		return "", fmt.Errorf("%w: unreadable response", out.ErrUpstream)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: status %d", out.ErrUpstream, resp.StatusCode)
	}
	var r ollamaResponse
	if err := json.Unmarshal(data, &r); err != nil || !r.Done {
		return "", fmt.Errorf("%w: malformed response", out.ErrUpstream)
	}
	return r.Message.Content, nil
}
