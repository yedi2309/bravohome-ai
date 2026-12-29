package dto

// AIProviderConfig es el proveedor de IA activo de un usuario, con su clave
// en claro. Solo vive en memoria durante una petición de IA (ADR-021).
type AIProviderConfig struct {
	Provider  string
	APIKey    string
	Model     string
	VisionKey string
}

// AIProviderStatus describe una clave guardada sin revelarla: si existe, sus
// últimos caracteres y el modelo elegido.
type AIProviderStatus struct {
	ID         string
	Configured bool
	KeyHint    string
	Model      string
}

// AISettingsOut son los ajustes de IA del usuario. Nunca incluye claves.
type AISettingsOut struct {
	// Provider es el proveedor activo ("" = la IA del servidor).
	Provider  string
	Providers []AIProviderStatus
	Vision    AIProviderStatus
}

// UpdateAISettingsCmd modifica los ajustes de IA. En las claves y modelos,
// nil deja el valor como está y "" lo borra.
type UpdateAISettingsCmd struct {
	Provider       *string
	GeminiKey      *string
	AnthropicKey   *string
	OpenAIKey      *string
	VisionKey      *string
	GeminiModel    *string
	AnthropicModel *string
	OpenAIModel    *string
}
