package vo

import (
	"net/mail"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// MaxEmailLength es el máximo práctico de una dirección (RFC 5321).
const MaxEmailLength = 254

// Email es una dirección de correo normalizada (sin espacios y en minúsculas).
type Email struct {
	value string
}

// ParseEmail valida y normaliza una dirección. Rechaza nombres visibles
// ("Ana <ana@x.com>") y direcciones sin dominio con punto.
func ParseEmail(s string) (Email, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return Email{}, domain.NewValidation("email", "is required")
	}
	if len(s) > MaxEmailLength {
		return Email{}, domain.NewValidation("email", "is too long")
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Name != "" || addr.Address != s {
		return Email{}, domain.NewValidation("email", "is not a valid address")
	}
	at := strings.LastIndexByte(s, '@')
	if at <= 0 || !strings.Contains(s[at+1:], ".") {
		return Email{}, domain.NewValidation("email", "is not a valid address")
	}
	return Email{value: s}, nil
}

// MustEmail es ParseEmail que entra en pánico; solo para tests.
func MustEmail(s string) Email {
	e, err := ParseEmail(s)
	if err != nil {
		panic(err)
	}
	return e
}

// IsZero indica si no hay dirección.
func (e Email) IsZero() bool { return e.value == "" }

func (e Email) String() string { return e.value }

// LocalPart devuelve la parte anterior a la arroba.
func (e Email) LocalPart() string {
	if i := strings.LastIndexByte(e.value, '@'); i > 0 {
		return e.value[:i]
	}
	return e.value
}
