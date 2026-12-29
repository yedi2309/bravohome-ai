package identity

import (
	"strings"
	"testing"
)

func TestParseAIProvider(t *testing.T) {
	for in, want := range map[string]AIProvider{
		"": AIProviderNone, " Gemini ": AIProviderGemini, "ANTHROPIC": AIProviderAnthropic, "openai": AIProviderOpenAI,
	} {
		got, err := ParseAIProvider(in)
		if err != nil || got != want {
			t.Errorf("ParseAIProvider(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ParseAIProvider("mistral"); err == nil {
		t.Error("unknown provider must fail")
	}
}

func TestAICredentialsKeyAndModel(t *testing.T) {
	c := AICredentials{
		GeminiKey: "g", AnthropicKey: "a", OpenAIKey: "o",
		GeminiModel: "gm", AnthropicModel: "am", OpenAIModel: "om",
	}
	for p, want := range map[AIProvider][2]string{
		AIProviderGemini: {"g", "gm"}, AIProviderAnthropic: {"a", "am"}, AIProviderOpenAI: {"o", "om"}, AIProviderNone: {"", ""},
	} {
		if c.Key(p) != want[0] || c.Model(p) != want[1] {
			t.Errorf("%q: key %q model %q", p, c.Key(p), c.Model(p))
		}
	}
	if c.Empty() || !(AICredentials{}).Empty() {
		t.Error("Empty")
	}
}

func TestAICredentialsValidate(t *testing.T) {
	ok := AICredentials{Provider: AIProviderOpenAI, OpenAIKey: "sk-proj-abc", OpenAIModel: "gpt-5-mini"}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid credentials: %v", err)
	}
	for name, c := range map[string]AICredentials{
		"provider without key": {Provider: AIProviderAnthropic, GeminiKey: "g"},
		"unknown provider":     {Provider: "mistral"},
		"key with space":       {GeminiKey: "abc def"},
		"key with newline":     {VisionKey: "abc\nX-Injected: 1"},
		"non ascii key":        {OpenAIKey: "clave-ñ"},
		"key too long":         {AnthropicKey: strings.Repeat("k", MaxAIKeyLength+1)},
		"model too long":       {GeminiModel: strings.Repeat("m", MaxAIModelLength+1)},
		"model with space":     {AnthropicModel: "claude opus"},
	} {
		if err := c.Validate(); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
}

func TestAIKeyHint(t *testing.T) {
	if got := AIKeyHint("sk-ant-api03-abcdWXYZ"); got != "WXYZ" {
		t.Errorf("hint = %q", got)
	}
	// Una clave corta no se insinúa: los 4 caracteres serían media clave.
	if got := AIKeyHint("short12"); got != "" {
		t.Errorf("short key hint = %q", got)
	}
}
