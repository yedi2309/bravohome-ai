package ai

import (
	"context"
	"errors"
	"fmt"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// ChainEnricher implementa out.AIEnricher probando varios proveedores en
// orden (ADR-020): primero el modelo local (Ollama) y, si no responde o no
// reconoce el producto, Gemini + Cloud Vision. Los eslabones deshabilitados
// se saltan.
type ChainEnricher struct {
	links []out.AIEnricher
}

var _ out.AIEnricher = (*ChainEnricher)(nil)

// NewChainEnricher crea la cadena en el orden dado e ignora los nil.
func NewChainEnricher(links ...out.AIEnricher) *ChainEnricher {
	c := &ChainEnricher{}
	for _, l := range links {
		if l != nil {
			c.links = append(c.links, l)
		}
	}
	return c
}

// Enabled es true si algún eslabón está habilitado.
func (c *ChainEnricher) Enabled() bool {
	for _, l := range c.links {
		if l.Enabled() {
			return true
		}
	}
	return false
}

// LookupByText devuelve la primera propuesta que consiga un eslabón.
func (c *ChainEnricher) LookupByText(ctx context.Context, cmd dto.AILookupCmd) (dto.ProductSuggestion, error) {
	return firstOK(ctx, c.links, func(l out.AIEnricher) (dto.ProductSuggestion, error) {
		return l.LookupByText(ctx, cmd)
	})
}

// LookupByPicture devuelve la primera identificación que consiga un eslabón.
func (c *ChainEnricher) LookupByPicture(ctx context.Context, cmd dto.PictureLookupCmd) (dto.PictureSuggestion, error) {
	return firstOK(ctx, c.links, func(l out.AIEnricher) (dto.PictureSuggestion, error) {
		return l.LookupByPicture(ctx, cmd)
	})
}

// firstOK recorre los eslabones habilitados hasta el primer éxito. Si la
// petición se cancela, se detiene. Si todos fallan, devuelve ErrNoMatch
// cuando alguno respondió sin reconocer el producto (422 es más útil que un
// 502 del siguiente) y, si no, el último error.
func firstOK[T any](ctx context.Context, links []out.AIEnricher, call func(out.AIEnricher) (T, error)) (T, error) {
	var zero T
	// El caso de uso comprueba Enabled antes de llamar; este valor solo se
	// devuelve si ningún eslabón está habilitado.
	last := fmt.Errorf("%w: no AI provider enabled", out.ErrUpstream)
	noMatch := false
	for _, l := range links {
		if !l.Enabled() {
			continue
		}
		res, err := call(l)
		if err == nil {
			return res, nil
		}
		if ctx.Err() != nil {
			return zero, err
		}
		if errors.Is(err, out.ErrNoMatch) {
			noMatch = true
		}
		last = err
	}
	if noMatch {
		return zero, out.ErrNoMatch
	}
	return zero, last
}
