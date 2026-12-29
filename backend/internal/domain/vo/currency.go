package vo

import (
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// DefaultCurrency es la moneda de una colección nueva (euro: la aplicación
// se distribuye en español para España).
const DefaultCurrency CurrencyCode = "EUR"

// CurrencyCode es un código de moneda ISO 4217 de tres letras.
// La lista de monedas admitidas la aporta la configuración; aquí solo se
// valida el formato.
type CurrencyCode string

// ParseCurrencyCode normaliza a mayúsculas y valida tres letras A–Z.
func ParseCurrencyCode(s string) (CurrencyCode, error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) != 3 {
		return "", domain.NewValidation("currency", "must be a 3-letter ISO 4217 code")
	}
	for i := range len(s) {
		if s[i] < 'A' || s[i] > 'Z' {
			return "", domain.NewValidation("currency", "must be a 3-letter ISO 4217 code")
		}
	}
	return CurrencyCode(s), nil
}

func (c CurrencyCode) String() string { return string(c) }
