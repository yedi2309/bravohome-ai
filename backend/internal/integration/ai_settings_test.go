package integration

import (
	"bytes"
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// aiFactorySpy registra la configuración con la que se creó el proveedor
// del usuario y devuelve un doble que contesta con su nombre (ADR-021).
type aiFactorySpy struct {
	mu   sync.Mutex
	last *dto.AIProviderConfig
}

func (f *aiFactorySpy) For(cfg dto.AIProviderConfig) out.AIEnricher {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last = &cfg
	return userAIStub{provider: cfg.Provider}
}

func (f *aiFactorySpy) lastConfig() *dto.AIProviderConfig {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last
}

type userAIStub struct{ provider string }

func (u userAIStub) Enabled() bool { return true }

func (u userAIStub) LookupByText(context.Context, dto.AILookupCmd) (dto.ProductSuggestion, error) {
	return dto.ProductSuggestion{Name: "via " + u.provider, Tags: []string{}}, nil
}

func (u userAIStub) LookupByPicture(context.Context, dto.PictureLookupCmd) (dto.PictureSuggestion, error) {
	return dto.PictureSuggestion{ProductSuggestion: dto.ProductSuggestion{Name: "photo via " + u.provider, Tags: []string{}}}, nil
}

type aiStatus struct {
	ID         string `json:"id"`
	Configured bool   `json:"configured"`
	KeyHint    string `json:"keyHint"`
	Model      string `json:"model"`
}

type aiSettings struct {
	Provider  string     `json:"provider"`
	Providers []aiStatus `json:"providers"`
	Vision    aiStatus   `json:"vision"`
}

func (s aiSettings) provider(id string) aiStatus {
	for _, p := range s.Providers {
		if p.ID == id {
			return p
		}
	}
	return aiStatus{}
}

const anthropicTestKey = "sk-ant-api03-test-secret-key-WXYZ"

// TestAISettingsKeysAreStoredEncryptedAndNeverReturned: las claves se
// guardan cifradas, la API solo devuelve su estado y la IA del usuario
// sustituye a la del servidor (RF-AI-KEYS, ADR-021).
func TestAISettingsKeysAreStoredEncryptedAndNeverReturned(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")

	// Arrange: sin claves, la IA del servidor sigue mandando (y está apagada).
	var s aiSettings
	h.call(ana, http.MethodGet, "/api/v1/users/self/ai", nil, http.StatusOK, &s)
	if s.Provider != "" || len(s.Providers) != 3 || s.provider("anthropic").Configured || s.Vision.Configured {
		t.Fatalf("empty settings = %+v", s)
	}
	lookup := map[string]any{"prompt": "taladro bosch gsb 18v"}
	h.call(ana, http.MethodPost, "/api/v1/products/ai-lookup", lookup, http.StatusServiceUnavailable, nil)

	// Act: Ana guarda su clave de Anthropic y la elige.
	r := h.call(ana, http.MethodPut, "/api/v1/users/self/ai", map[string]any{
		"provider": "anthropic", "anthropicKey": "  " + anthropicTestKey + " ", "anthropicModel": "claude-sonnet-5-5",
	}, http.StatusOK, &s)

	// Assert: estado sin la clave, en la respuesta y en la base de datos.
	if bytes.Contains(r.body, []byte("test-secret")) || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("response leaks the key or is cacheable: %s", r.body)
	}
	a := s.provider("anthropic")
	if s.Provider != "anthropic" || !a.Configured || a.KeyHint != "WXYZ" || a.Model != "claude-sonnet-5-5" {
		t.Fatalf("after save = %+v", s)
	}
	stored, err := h.repos.AICredentials.GetAICredentials(context.Background(), mustUser(t, h, ana.email))
	if err != nil || len(stored) == 0 || bytes.Contains(stored, []byte("test-secret")) {
		t.Fatalf("stored blob must be encrypted: %q, %v", stored, err)
	}
	var again aiSettings
	h.call(ana, http.MethodGet, "/api/v1/users/self/ai", nil, http.StatusOK, &again)
	if again.provider("anthropic").KeyHint != "WXYZ" || again.Provider != "anthropic" {
		t.Fatalf("settings not persisted: %+v", again)
	}

	// La IA de Ana usa su proveedor, con la clave sin espacios.
	var sug struct {
		Name string `json:"name"`
	}
	h.call(ana, http.MethodPost, "/api/v1/products/ai-lookup", lookup, http.StatusOK, &sug)
	cfg := h.aiFactory.lastConfig()
	if sug.Name != "via anthropic" || cfg == nil || cfg.APIKey != anthropicTestKey || cfg.Model != "claude-sonnet-5-5" {
		t.Fatalf("user provider not used: %q, %+v", sug.Name, cfg)
	}

	// Bob no ve ni usa las claves de Ana: son personales.
	bob := h.newSession("bob@example.com")
	var bobs aiSettings
	h.call(bob, http.MethodGet, "/api/v1/users/self/ai", nil, http.StatusOK, &bobs)
	if bobs.Provider != "" || bobs.provider("anthropic").Configured {
		t.Fatalf("bob sees ana's keys: %+v", bobs)
	}
	h.call(bob, http.MethodPost, "/api/v1/products/ai-lookup", lookup, http.StatusServiceUnavailable, nil)

	// Borrar la clave del proveedor activo vuelve a la IA del servidor.
	h.call(ana, http.MethodPut, "/api/v1/users/self/ai", map[string]any{"anthropicKey": ""}, http.StatusOK, &s)
	if s.Provider != "" || s.provider("anthropic").Configured || s.provider("anthropic").Model != "claude-sonnet-5-5" {
		t.Fatalf("after delete = %+v", s)
	}
	h.ai.enabled = true
	h.call(ana, http.MethodPost, "/api/v1/products/ai-lookup", lookup, http.StatusOK, &sug)
	if sug.Name != "Bosch GSB 18V" {
		t.Fatalf("server AI expected, got %q", sug.Name)
	}
}

// TestAISettingsValidation: proveedor sin clave, proveedor desconocido,
// claves con espacios o demasiado largas y campos desconocidos son 400.
func TestAISettingsValidation(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	long := string(bytes.Repeat([]byte("k"), 513))
	for name, body := range map[string]map[string]any{
		"provider without key": {"provider": "openai"},
		"unknown provider":     {"provider": "mistral", "openaiKey": "sk-abcdefghijkl"},
		"key with spaces":      {"geminiKey": "abc def ghi jkl"},
		"key too long":         {"geminiKey": long},
		"unknown field":        {"apiKey": "x"},
	} {
		t.Run(name, func(t *testing.T) {
			h.call(ana, http.MethodPut, "/api/v1/users/self/ai", body, http.StatusBadRequest, nil)
		})
	}

	// Gemini con Cloud Vision: la clave de Vision viaja solo con Gemini, y
	// volver a la IA del servidor ("") es válido.
	var s aiSettings
	h.call(ana, http.MethodPut, "/api/v1/users/self/ai", map[string]any{
		"provider": "gemini", "geminiKey": "AIza-gemini-key-1234", "visionKey": "AIza-vision-key-5678",
	}, http.StatusOK, &s)
	if s.Provider != "gemini" || !s.Vision.Configured || s.Vision.KeyHint != "5678" {
		t.Fatalf("gemini + vision = %+v", s)
	}
	h.ai.enabled = true
	h.call(ana, http.MethodPost, "/api/v1/products/ai-lookup", map[string]any{"prompt": "lámpara"}, http.StatusOK, nil)
	if cfg := h.aiFactory.lastConfig(); cfg == nil || cfg.Provider != "gemini" || cfg.VisionKey != "AIza-vision-key-5678" {
		t.Fatalf("gemini config = %+v", cfg)
	}
	h.call(ana, http.MethodPut, "/api/v1/users/self/ai", map[string]any{"provider": ""}, http.StatusOK, &s)
	if s.Provider != "" || !s.provider("gemini").Configured {
		t.Fatalf("back to server AI = %+v", s)
	}
}

// TestAISettingsRequireSession: sin sesión, 401.
func TestAISettingsRequireSession(t *testing.T) {
	h := newHarness(t)
	if r := h.do(req{method: http.MethodGet, path: "/api/v1/users/self/ai"}); r.status != http.StatusUnauthorized {
		t.Fatalf("anonymous GET: %d", r.status)
	}
	if r := h.do(req{method: http.MethodPut, path: "/api/v1/users/self/ai", body: map[string]any{}}); r.status != http.StatusUnauthorized {
		t.Fatalf("anonymous PUT: %d", r.status)
	}
}
