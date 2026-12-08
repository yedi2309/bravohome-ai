package identity

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// Política de contraseñas alineada con NIST SP 800-63B:
//   - longitud mínima 12 y máxima 128, contada en caracteres Unicode;
//   - se admiten espacios y cualquier carácter imprimible (passphrases);
//   - sin reglas de composición obligatoria ni caducidad periódica;
//   - se rechazan valores triviales ligados al contexto de la cuenta.
const (
	MinPasswordLength = 12
	MaxPasswordLength = 128
	// MinDemoPasswordLength es el mínimo de NIST SP 800-63B (8) para la
	// contraseña de la cuenta demo, que fija el operador y es pública por
	// diseño (BRAVOHOME_DEMO_PASSWORD, "demodemo" por defecto).
	MinDemoPasswordLength = 8
)

// ValidatePassword aplica la política a una contraseña nueva. email y name
// son el contexto de la cuenta y pueden estar vacíos.
func ValidatePassword(password, email, name string) error {
	n := utf8.RuneCountInString(password)
	switch {
	case !utf8.ValidString(password):
		return domain.NewValidation("password", "must be valid UTF-8")
	case n < MinPasswordLength:
		return domain.NewValidation("password", "must be at least 12 characters")
	case n > MaxPasswordLength:
		return domain.NewValidation("password", "must be at most 128 characters")
	}
	for _, r := range password {
		if unicode.IsControl(r) {
			return domain.NewValidation("password", "must not contain control characters")
		}
	}
	if strings.TrimSpace(password) == "" {
		return domain.NewValidation("password", "must not be only whitespace")
	}
	if isSingleRepeatedRune(password) {
		return domain.NewValidation("password", "must not repeat a single character")
	}
	lower := strings.ToLower(password)
	for _, ctx := range contextWords(email, name) {
		if lower == ctx {
			return domain.NewValidation("password", "must not match your email or name")
		}
	}
	return nil
}

// ValidatePasswordLength solo comprueba la longitud; se usa al verificar una
// contraseña existente (login) para acotar el trabajo de Argon2id.
func ValidatePasswordLength(password string) error {
	if utf8.RuneCountInString(password) > MaxPasswordLength {
		return domain.NewValidation("password", "must be at most 128 characters")
	}
	return nil
}

func isSingleRepeatedRune(s string) bool {
	first, _ := utf8.DecodeRuneInString(s)
	for _, r := range s {
		if r != first {
			return false
		}
	}
	return true
}

func contextWords(email, name string) []string {
	var words []string
	if email = strings.ToLower(strings.TrimSpace(email)); email != "" {
		words = append(words, email)
		if at := strings.LastIndexByte(email, '@'); at > 0 {
			words = append(words, email[:at])
		}
	}
	if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
		words = append(words, name, strings.ReplaceAll(name, " ", ""))
	}
	return words
}
