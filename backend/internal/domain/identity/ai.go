package identity

import (
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// AIProvider es la IA externa que el usuario elige para catalogar (ADR-021).
type AIProvider string

// Proveedores admitidos. AIProviderNone usa la IA que configure el servidor.
const (
	AIProviderNone      AIProvider = ""
	AIProviderGemini    AIProvider = "gemini"
	AIProviderAnthropic AIProvider = "anthropic"
	AIProviderOpenAI    AIProvider = "openai"
)

// AIProviders son los proveedores elegibles, en el orden en que se muestran.
var AIProviders = []AIProvider{AIProviderGemini, AIProviderAnthropic, AIProviderOpenAI}

// Límites de las credenciales de IA.
const (
	MaxAIKeyLength   = 512
	MaxAIModelLength = 100
	aiKeyHintLength  = 4
)

// ParseAIProvider valida el nombre de un proveedor ("" es ninguno).
func ParseAIProvider(s string) (AIProvider, error) {
	p := AIProvider(strings.ToLower(strings.TrimSpace(s)))
	if p == AIProviderNone {
		return p, nil
	}
	for _, known := range AIProviders {
		if p == known {
			return p, nil
		}
	}
	return "", domain.NewValidation("provider", "must be gemini, anthropic or openai")
}

// AICredentials son las claves de IA de un usuario. Solo existen en claro en
// memoria: se guardan cifradas y nunca se devuelven por la API.
type AICredentials struct {
	Provider       AIProvider `json:"provider"`
	GeminiKey      string     `json:"geminiKey,omitempty"`
	AnthropicKey   string     `json:"anthropicKey,omitempty"`
	OpenAIKey      string     `json:"openaiKey,omitempty"`
	VisionKey      string     `json:"visionKey,omitempty"`
	GeminiModel    string     `json:"geminiModel,omitempty"`
	AnthropicModel string     `json:"anthropicModel,omitempty"`
	OpenAIModel    string     `json:"openaiModel,omitempty"`
}

// Key es la clave guardada para un proveedor.
func (c AICredentials) Key(p AIProvider) string {
	switch p {
	case AIProviderGemini:
		return c.GeminiKey
	case AIProviderAnthropic:
		return c.AnthropicKey
	case AIProviderOpenAI:
		return c.OpenAIKey
	}
	return ""
}

// Model es el modelo elegido para un proveedor ("" = el predeterminado).
func (c AICredentials) Model(p AIProvider) string {
	switch p {
	case AIProviderGemini:
		return c.GeminiModel
	case AIProviderAnthropic:
		return c.AnthropicModel
	case AIProviderOpenAI:
		return c.OpenAIModel
	}
	return ""
}

// Empty indica que no hay nada que guardar.
func (c AICredentials) Empty() bool { return c == AICredentials{} }

// Validate comprueba longitudes, caracteres y que el proveedor elegido
// tenga clave.
func (c AICredentials) Validate() error {
	if _, err := ParseAIProvider(string(c.Provider)); err != nil {
		return err
	}
	for field, key := range map[string]string{
		"geminiKey": c.GeminiKey, "anthropicKey": c.AnthropicKey, "openaiKey": c.OpenAIKey, "visionKey": c.VisionKey,
	} {
		if len(key) > MaxAIKeyLength || !printableASCII(key) {
			return domain.NewValidation(field, "must be printable ASCII without spaces, max 512 characters")
		}
	}
	for field, model := range map[string]string{
		"geminiModel": c.GeminiModel, "anthropicModel": c.AnthropicModel, "openaiModel": c.OpenAIModel,
	} {
		if len(model) > MaxAIModelLength || !printableASCII(model) {
			return domain.NewValidation(field, "must be printable ASCII without spaces, max 100 characters")
		}
	}
	if c.Provider != AIProviderNone && c.Key(c.Provider) == "" {
		return domain.NewValidation("provider", "has no API key")
	}
	return nil
}

// AIKeyHint son los últimos caracteres de una clave, para que la persona
// reconozca cuál guardó sin volver a verla entera.
func AIKeyHint(key string) string {
	if len(key) <= aiKeyHintLength*2 {
		return ""
	}
	return key[len(key)-aiKeyHintLength:]
}

// printableASCII rechaza espacios y caracteres de control: una clave o un
// nombre de modelo nunca los llevan, y así no pueden inyectar cabeceras.
func printableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}
