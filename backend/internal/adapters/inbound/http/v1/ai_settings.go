package v1

import (
	"net/http"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
)

// AIProviderStatusResponse es el estado de una clave de IA: nunca la clave.
type AIProviderStatusResponse struct {
	ID         string `json:"id"`
	Configured bool   `json:"configured"`
	// KeyHint son los últimos 4 caracteres de la clave guardada.
	KeyHint string `json:"keyHint"`
	Model   string `json:"model"`
}

// AISettingsResponse son los ajustes de IA del usuario (ADR-021).
type AISettingsResponse struct {
	// Provider es el proveedor activo: "", "gemini", "anthropic" u "openai".
	// Vacío = la IA configurada en el servidor.
	Provider  string                     `json:"provider"`
	Providers []AIProviderStatusResponse `json:"providers"`
	Vision    AIProviderStatusResponse   `json:"vision"`
}

// UpdateAISettingsRequest cambia los ajustes de IA. Un campo ausente no se
// toca; una cadena vacía borra la clave o el modelo.
type UpdateAISettingsRequest struct {
	// Provider: "gemini", "anthropic", "openai" o "" (la IA del servidor). El
	// dominio valida el nombre (identity.ParseAIProvider).
	Provider       *string `json:"provider,omitempty" validate:"omitempty,max=20"`
	GeminiKey      *string `json:"geminiKey,omitempty" validate:"omitempty,max=512"`
	AnthropicKey   *string `json:"anthropicKey,omitempty" validate:"omitempty,max=512"`
	OpenAIKey      *string `json:"openaiKey,omitempty" validate:"omitempty,max=512"`
	VisionKey      *string `json:"visionKey,omitempty" validate:"omitempty,max=512"`
	GeminiModel    *string `json:"geminiModel,omitempty" validate:"omitempty,max=100"`
	AnthropicModel *string `json:"anthropicModel,omitempty" validate:"omitempty,max=100"`
	OpenAIModel    *string `json:"openaiModel,omitempty" validate:"omitempty,max=100"`
}

func aiSettingsResponse(o dto.AISettingsOut) AISettingsResponse {
	st := func(s dto.AIProviderStatus) AIProviderStatusResponse {
		return AIProviderStatusResponse{ID: s.ID, Configured: s.Configured, KeyHint: s.KeyHint, Model: s.Model}
	}
	r := AISettingsResponse{Provider: o.Provider, Providers: []AIProviderStatusResponse{}, Vision: st(o.Vision)}
	for _, p := range o.Providers {
		r.Providers = append(r.Providers, st(p))
	}
	return r
}

// HandleGetAISettings godoc
//
//	@Summary	Ajustes de IA externa del usuario (sin claves)
//	@Tags		User
//	@Security	Bearer
//	@Produce	json
//	@Success	200	{object}	AISettingsResponse
//	@Failure	401	{object}	web.ErrorBody
//	@Router		/v1/users/self/ai [get]
func (c *Controller) HandleGetAISettings(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	out, err := c.AISettings.Get(r.Context(), a)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	web.JSON(w, http.StatusOK, aiSettingsResponse(out))
	return nil
}

// HandlePutAISettings godoc
//
//	@Summary	Guardar claves de IA externa (Gemini, Anthropic, OpenAI, Cloud Vision)
//	@Tags		User
//	@Security	Bearer
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		UpdateAISettingsRequest	true	"Proveedor, claves y modelos"
//	@Success	200		{object}	AISettingsResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Failure	401		{object}	web.ErrorBody
//	@Router		/v1/users/self/ai [put]
func (c *Controller) HandlePutAISettings(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req UpdateAISettingsRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	out, err := c.AISettings.Update(r.Context(), a, dto.UpdateAISettingsCmd{
		Provider: req.Provider, GeminiKey: req.GeminiKey, AnthropicKey: req.AnthropicKey, OpenAIKey: req.OpenAIKey,
		VisionKey: req.VisionKey, GeminiModel: req.GeminiModel, AnthropicModel: req.AnthropicModel, OpenAIModel: req.OpenAIModel,
	})
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	web.JSON(w, http.StatusOK, aiSettingsResponse(out))
	return nil
}
