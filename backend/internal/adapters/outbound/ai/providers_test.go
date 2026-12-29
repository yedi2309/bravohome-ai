package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// productJSON es la ficha que devuelven los modelos falsos.
const productJSON = `{"name":"Bosch GSB 18V-55","description":"Taladro percutor sin cable.","manufacturer":"Bosch",` +
	`"modelNumber":"06019H5300","tags":["tools","Electrónica"],` +
	`"price":{"amount":129.99,"currency":"EUR","store":"Amazon","url":"https://shop.example/p"},` +
	`"imageUrls":[],"productPageUrls":["https://bosch.example/gsb"]}`

var testNow = func() time.Time { return time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC) }

// recorder guarda las peticiones que recibe un proveedor falso.
type recorder struct {
	mu     sync.Mutex
	bodies []map[string]any
	header []http.Header
	paths  []string
}

func (r *recorder) add(req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bodies = append(r.bodies, m)
	r.header = append(r.header, req.Header.Clone())
	r.paths = append(r.paths, req.URL.Path)
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.bodies)
}

func common() LLMOptions {
	return LLMOptions{Country: "Spain", Currency: "EUR", PreferredShop: "amazon.es", Now: testNow}
}

// --- Anthropic ------------------------------------------------------------------

func anthropicMessage(stop string, content ...map[string]any) map[string]any {
	return map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-5",
		"content": content, "stop_reason": stop, "stop_sequence": nil,
		"usage": map[string]any{"input_tokens": 10, "output_tokens": 10},
	}
}

func TestAnthropicTextLookup(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r)
		writeJSON(w, anthropicMessage("end_turn", map[string]any{
			"type": "text", "text": "Aquí está:\n" + productJSON,
			"citations": []map[string]any{{
				"type": "web_search_result_location", "url": "https://review.example/gsb", "title": "Review",
				"cited_text": "precio", "encrypted_index": "x",
			}},
		}))
	}))
	defer srv.Close()

	e := NewAnthropicEnricher(AnthropicOptions{APIKey: "sk-ant-test", BaseURL: srv.URL, API: srv.Client()}, common())
	got, err := e.LookupByText(context.Background(), dto.AILookupCmd{Prompt: "taladro bosch", ExistingTags: []string{"tools"}, Language: "es"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Bosch GSB 18V-55" || got.Price == nil || got.Price.Amount != 129.99 || got.Price.Currency != "EUR" {
		t.Fatalf("suggestion = %+v", got)
	}
	if !strings.Contains(strings.Join(got.Sources, " "), "https://review.example/gsb") {
		t.Fatalf("citation missing from sources: %v", got.Sources)
	}
	h, body := rec.header[0], rec.bodies[0]
	// El SDK decide cómo envía la clave (x-api-key o Authorization: Bearer).
	keySent := h.Get("X-Api-Key") == "sk-ant-test" || h.Get("Authorization") == "Bearer sk-ant-test"
	if !keySent || !strings.Contains(h.Get("Anthropic-Beta"), "server-side-fallback-2026-07-01") {
		t.Fatalf("headers = %v", h)
	}
	if body["model"] != DefaultAnthropicModel || body["fallbacks"] != "default" {
		t.Fatalf("model/fallbacks = %v / %v", body["model"], body["fallbacks"])
	}
	tools, _ := body["tools"].([]any)
	if len(tools) != 1 || tools[0].(map[string]any)["type"] != "web_search_20260318" {
		t.Fatalf("tools = %v", body["tools"])
	}
	prompt := mustText(t, body)
	if strings.Contains(prompt, "Google Search") || !strings.Contains(prompt, "web search") || !strings.Contains(prompt, "Spain") {
		t.Fatalf("prompt not adapted: %s", prompt)
	}
}

func TestAnthropicPictureResumesPauseTurn(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r)
		if rec.count() == 1 {
			writeJSON(w, anthropicMessage("pause_turn", map[string]any{
				"type": "server_tool_use", "id": "srvtoolu_1", "name": "web_search", "input": map[string]any{"query": "bosch"},
			}))
			return
		}
		writeJSON(w, anthropicMessage("end_turn", map[string]any{"type": "text", "text": productJSON, "citations": nil}))
	}))
	defer srv.Close()

	e := NewAnthropicEnricher(AnthropicOptions{APIKey: "k", Model: "claude-sonnet-5-5", BaseURL: srv.URL, API: srv.Client()}, common())
	got, err := e.LookupByPicture(context.Background(), dto.PictureLookupCmd{Image: []byte("\x89PNG fake"), MimeType: "image/png"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Bosch GSB 18V-55" || got.Vision.BestGuess != got.Name || rec.count() != 2 {
		t.Fatalf("suggestion = %+v after %d calls", got, rec.count())
	}
	first, second := rec.bodies[0], rec.bodies[1]
	if first["model"] != "claude-sonnet-5-5" {
		t.Fatalf("model = %v", first["model"])
	}
	content := first["messages"].([]any)[0].(map[string]any)["content"].([]any)
	img := content[0].(map[string]any)
	if img["type"] != "image" || img["source"].(map[string]any)["media_type"] != "image/png" {
		t.Fatalf("image block = %v", img)
	}
	// La reanudación reenvía la respuesta pausada como turno del asistente.
	msgs := second["messages"].([]any)
	if len(msgs) != 2 || msgs[1].(map[string]any)["role"] != "assistant" {
		t.Fatalf("resumed messages = %v", msgs)
	}
}

func TestAnthropicErrorsAreUpstream(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"unauthorized": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
		},
		"refusal": func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, anthropicMessage("refusal"))
		},
		"always paused": func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, anthropicMessage("pause_turn", map[string]any{
				"type": "server_tool_use", "id": "srvtoolu_1", "name": "web_search", "input": map[string]any{},
			}))
		},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(handler)
			defer srv.Close()
			e := NewAnthropicEnricher(AnthropicOptions{APIKey: "k", BaseURL: srv.URL, API: srv.Client()}, common())
			_, err := e.LookupByText(context.Background(), dto.AILookupCmd{Prompt: "x"})
			if !errors.Is(err, out.ErrUpstream) || strings.Contains(err.Error(), "invalid x-api-key") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// --- OpenAI ---------------------------------------------------------------------

func TestOpenAILookups(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "completed",
			"output": []map[string]any{
				{"type": "web_search_call", "status": "completed"},
				{"type": "message", "content": []map[string]any{{
					"type": "output_text", "text": productJSON,
					"annotations": []map[string]any{{"type": "url_citation", "url": "https://shop.example/offer"}},
				}}},
			},
		})
	}))
	defer srv.Close()

	e := NewOpenAIEnricher(OpenAIOptions{APIKey: "sk-proj-test", BaseURL: srv.URL, API: srv.Client()}, common())
	got, err := e.LookupByText(context.Background(), dto.AILookupCmd{Prompt: "taladro"})
	if err != nil || got.Name != "Bosch GSB 18V-55" || !strings.Contains(strings.Join(got.Sources, " "), "https://shop.example/offer") {
		t.Fatalf("text lookup = %+v, %v", got, err)
	}
	pic, err := e.LookupByPicture(context.Background(), dto.PictureLookupCmd{Image: []byte("jpeg"), MimeType: "image/jpeg"})
	if err != nil || pic.Name != "Bosch GSB 18V-55" {
		t.Fatalf("picture lookup = %+v, %v", pic, err)
	}
	if rec.paths[0] != "/v1/responses" || rec.header[0].Get("Authorization") != "Bearer sk-proj-test" {
		t.Fatalf("request = %s %v", rec.paths[0], rec.header[0])
	}
	if rec.bodies[0]["model"] != DefaultOpenAIModel {
		t.Fatalf("model = %v", rec.bodies[0]["model"])
	}
	parts := rec.bodies[1]["input"].([]any)[0].(map[string]any)["content"].([]any)
	if len(parts) != 2 || !strings.HasPrefix(parts[1].(map[string]any)["image_url"].(string), "data:image/jpeg;base64,") {
		t.Fatalf("picture parts = %v", parts)
	}
}

func TestOpenAIFailures(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"bad key":         {http.StatusUnauthorized, `{"error":{"message":"Incorrect API key sk-proj-test"}}`, out.ErrUpstream},
		"incomplete":      {http.StatusOK, `{"status":"incomplete","output":[]}`, out.ErrUpstream},
		"malformed":       {http.StatusOK, `not json`, out.ErrUpstream},
		"no product JSON": {http.StatusOK, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"sorry"}]}]}`, out.ErrNoMatch},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.status)
				_, _ = io.WriteString(w, c.body)
			}))
			defer srv.Close()
			e := NewOpenAIEnricher(OpenAIOptions{APIKey: "sk-proj-test", BaseURL: srv.URL, API: srv.Client()}, common())
			_, err := e.LookupByPicture(context.Background(), dto.PictureLookupCmd{Image: []byte("x"), MimeType: "image/jpeg"})
			if !errors.Is(err, c.want) || strings.Contains(err.Error(), "sk-proj-test") {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
}

// --- Gemini sin Vision y fábrica ------------------------------------------------

func TestGeminiLLMSendsPhotoInline(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r)
		_ = json.NewEncoder(w).Encode(map[string]any{"candidates": []map[string]any{{
			"content": map[string]any{"parts": []map[string]any{{"text": productJSON}}},
		}}})
	}))
	defer srv.Close()

	e := NewGeminiLLMEnricher(Options{GeminiKey: "AIza-test", GeminiURL: srv.URL, API: srv.Client()}, common())
	got, err := e.LookupByPicture(context.Background(), dto.PictureLookupCmd{Image: []byte("photo"), MimeType: "image/png"})
	if err != nil || got.Name != "Bosch GSB 18V-55" {
		t.Fatalf("picture = %+v, %v", got, err)
	}
	if rec.header[0].Get("X-Goog-Api-Key") != "AIza-test" || !strings.HasSuffix(rec.paths[0], "/models/gemini-3.8-flash:generateContent") {
		t.Fatalf("request = %s %v", rec.paths[0], rec.header[0])
	}
	parts := rec.bodies[0]["contents"].([]any)[0].(map[string]any)["parts"].([]any)
	if len(parts) != 2 || parts[1].(map[string]any)["inlineData"].(map[string]any)["mimeType"] != "image/png" {
		t.Fatalf("parts = %v", parts)
	}
	if NewGeminiLLMEnricher(Options{}, common()).Enabled() {
		t.Fatal("Gemini without key must be disabled")
	}
}

func TestFactoryPicksTheUserProvider(t *testing.T) {
	f := NewFactory(FactoryOptions{Country: "Spain", Currency: "EUR"})
	if f.For(dto.AIProviderConfig{Provider: "anthropic"}) != nil || f.For(dto.AIProviderConfig{Provider: "mistral", APIKey: "k"}) != nil {
		t.Fatal("no key or unknown provider must give nil")
	}
	for provider, want := range map[string]string{
		"anthropic": "*ai.LLMEnricher", "openai": "*ai.LLMEnricher", "gemini": "*ai.LLMEnricher",
	} {
		e := f.For(dto.AIProviderConfig{Provider: provider, APIKey: "k"})
		if e == nil || !e.Enabled() || typeName(e) != want {
			t.Errorf("%s: %T", provider, e)
		}
	}
	// Con clave de Cloud Vision, Gemini usa el flujo Vision + Gemini.
	if e := f.For(dto.AIProviderConfig{Provider: "gemini", APIKey: "k", VisionKey: "v"}); typeName(e) != "*ai.Enricher" {
		t.Errorf("gemini + vision: %T", e)
	}
}

// typeName nombra el adaptador que creó la fábrica.
func typeName(v any) string {
	switch v.(type) {
	case *LLMEnricher:
		return "*ai.LLMEnricher"
	case *Enricher:
		return "*ai.Enricher"
	}
	return "other"
}

func mustText(t *testing.T, body map[string]any) string {
	t.Helper()
	msgs, _ := body["messages"].([]any)
	if len(msgs) == 0 {
		t.Fatalf("no messages in %v", body)
	}
	var b strings.Builder
	for _, c := range msgs[0].(map[string]any)["content"].([]any) {
		if m := c.(map[string]any); m["type"] == "text" {
			b.WriteString(m["text"].(string))
		}
	}
	return b.String()
}

// writeJSON responde como la API real: el SDK exige application/json.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
