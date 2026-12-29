package usecases

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// AIKeyResolver da el proveedor de IA activo de un usuario, con su clave en
// claro, para una petición de IA. ok es false si el usuario no eligió uno.
type AIKeyResolver interface {
	ResolveAI(ctx context.Context, userID vo.ID) (cfg dto.AIProviderConfig, ok bool, err error)
}

// AISettingsUseCase implementa in.AISettingsUseCase (ADR-021): cada usuario
// guarda sus claves de Gemini, Anthropic, OpenAI y Cloud Vision, cifradas
// con out.SecretBox. La API solo devuelve si existen y sus últimos
// caracteres; las claves en claro solo se usan dentro del servidor.
type AISettingsUseCase struct {
	repo out.AICredentialRepository
	box  out.SecretBox
}

var (
	_ in.AISettingsUseCase = (*AISettingsUseCase)(nil)
	_ AIKeyResolver        = (*AISettingsUseCase)(nil)
)

// NewAISettingsUseCase crea el caso de uso.
func NewAISettingsUseCase(repo out.AICredentialRepository, box out.SecretBox) (*AISettingsUseCase, error) {
	if repo == nil || box == nil {
		return nil, errIncomplete
	}
	return &AISettingsUseCase{repo: repo, box: box}, nil
}

// Get devuelve el estado de las claves del usuario, sin las claves.
func (uc *AISettingsUseCase) Get(ctx context.Context, actor dto.Actor) (dto.AISettingsOut, error) {
	if err := requireSelf(actor); err != nil {
		return dto.AISettingsOut{}, err
	}
	c, err := uc.load(ctx, actor.UserID)
	if err != nil {
		return dto.AISettingsOut{}, err
	}
	return aiSettingsOut(c), nil
}

// Update aplica los cambios: en claves y modelos, nil no toca el valor y ""
// lo borra. Borrar la clave del proveedor activo sin elegir otro vuelve a
// la IA del servidor.
func (uc *AISettingsUseCase) Update(ctx context.Context, actor dto.Actor, cmd dto.UpdateAISettingsCmd) (dto.AISettingsOut, error) {
	if err := requireSelf(actor); err != nil {
		return dto.AISettingsOut{}, err
	}
	c, err := uc.load(ctx, actor.UserID)
	if err != nil {
		return dto.AISettingsOut{}, err
	}
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = strings.TrimSpace(*v)
		}
	}
	set(&c.GeminiKey, cmd.GeminiKey)
	set(&c.AnthropicKey, cmd.AnthropicKey)
	set(&c.OpenAIKey, cmd.OpenAIKey)
	set(&c.VisionKey, cmd.VisionKey)
	set(&c.GeminiModel, cmd.GeminiModel)
	set(&c.AnthropicModel, cmd.AnthropicModel)
	set(&c.OpenAIModel, cmd.OpenAIModel)
	if cmd.Provider != nil {
		p, err := identity.ParseAIProvider(*cmd.Provider)
		if err != nil {
			return dto.AISettingsOut{}, err
		}
		c.Provider = p
	} else if c.Provider != identity.AIProviderNone && c.Key(c.Provider) == "" {
		c.Provider = identity.AIProviderNone
	}
	if err := c.Validate(); err != nil {
		return dto.AISettingsOut{}, err
	}
	if err := uc.save(ctx, actor.UserID, c); err != nil {
		return dto.AISettingsOut{}, err
	}
	return aiSettingsOut(c), nil
}

// ResolveAI implementa AIKeyResolver para ProductUseCase.
func (uc *AISettingsUseCase) ResolveAI(ctx context.Context, userID vo.ID) (dto.AIProviderConfig, bool, error) {
	c, err := uc.load(ctx, userID)
	if err != nil || c.Provider == identity.AIProviderNone {
		return dto.AIProviderConfig{}, false, err
	}
	cfg := dto.AIProviderConfig{Provider: string(c.Provider), APIKey: c.Key(c.Provider), Model: c.Model(c.Provider)}
	if c.Provider == identity.AIProviderGemini {
		cfg.VisionKey = c.VisionKey
	}
	return cfg, cfg.APIKey != "", nil
}

// load lee y descifra las claves. Un blob que ya no se puede descifrar (el
// operador cambió el pepper) o que no es JSON válido se trata como "sin
// claves": la persona las vuelve a introducir y nada falla con 500.
func (uc *AISettingsUseCase) load(ctx context.Context, userID vo.ID) (identity.AICredentials, error) {
	sealed, err := uc.repo.GetAICredentials(ctx, userID)
	if err != nil || len(sealed) == 0 {
		return identity.AICredentials{}, err
	}
	plain, err := uc.box.Open(sealed)
	if err != nil {
		return identity.AICredentials{}, nil
	}
	var c identity.AICredentials
	if json.Unmarshal(plain, &c) != nil || c.Validate() != nil {
		return identity.AICredentials{}, nil
	}
	return c, nil
}

func (uc *AISettingsUseCase) save(ctx context.Context, userID vo.ID, c identity.AICredentials) error {
	if c.Empty() {
		return uc.repo.SetAICredentials(ctx, userID, nil)
	}
	plain, err := json.Marshal(c)
	if err != nil {
		return err
	}
	sealed, err := uc.box.Seal(plain)
	if err != nil {
		return err
	}
	return uc.repo.SetAICredentials(ctx, userID, sealed)
}

// requireSelf exige un usuario con sesión o API key de rol user: las claves
// son personales y no se gestionan con tokens de adjuntos.
func requireSelf(actor dto.Actor) error {
	if actor.UserID.IsZero() {
		return domain.ErrUnauthorized
	}
	return actor.RequireUserToken()
}

func aiSettingsOut(c identity.AICredentials) dto.AISettingsOut {
	status := func(id, key, model string) dto.AIProviderStatus {
		return dto.AIProviderStatus{ID: id, Configured: key != "", KeyHint: identity.AIKeyHint(key), Model: model}
	}
	o := dto.AISettingsOut{Provider: string(c.Provider)}
	for _, p := range identity.AIProviders {
		o.Providers = append(o.Providers, status(string(p), c.Key(p), c.Model(p)))
	}
	o.Vision = status("vision", c.VisionKey, "")
	return o
}
