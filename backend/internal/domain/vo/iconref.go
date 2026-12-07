package vo

import (
	"regexp"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// IconRef referencia el icono de una entidad, tipo o etiqueta:
//   - "" sin icono;
//   - "prefix:name" icono de Iconify (p. ej. "mdi:sofa");
//   - "custom:<sha256>.<ext>" icono subido y almacenado por hash.
type IconRef string

// CustomIconPrefix marca un icono subido por el usuario.
const CustomIconPrefix = "custom:"

var (
	iconifyRe    = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*:[a-z0-9]+(?:[-_][a-z0-9]+)*$`)
	customFileRe = regexp.MustCompile(`^[a-f0-9]{64}\.(?:svg|png|jpg|webp|gif)$`)
)

// MaxIconRefLength limita la longitud de la referencia.
const MaxIconRefLength = 128

// ParseIconRef valida una referencia de icono.
func ParseIconRef(s string) (IconRef, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if len(s) > MaxIconRefLength {
		return "", domain.NewValidation("icon", "is too long")
	}
	if file, ok := strings.CutPrefix(s, CustomIconPrefix); ok {
		if !customFileRe.MatchString(file) {
			return "", domain.NewValidation("icon", "invalid custom icon reference")
		}
		return IconRef(s), nil
	}
	if !iconifyRe.MatchString(s) {
		return "", domain.NewValidation("icon", "must be prefix:name or custom:<sha256>.<ext>")
	}
	return IconRef(s), nil
}

// ValidCustomIconFile indica si name es un nombre de fichero de icono válido
// (`^[a-f0-9]{64}\.(svg|png|jpg|webp|gif)$`).
func ValidCustomIconFile(name string) bool { return customFileRe.MatchString(name) }

// IsCustom indica si es un icono subido.
func (r IconRef) IsCustom() bool { return strings.HasPrefix(string(r), CustomIconPrefix) }

// CustomFile devuelve el nombre de fichero de un icono subido.
func (r IconRef) CustomFile() (string, bool) {
	return strings.CutPrefix(string(r), CustomIconPrefix)
}

// Iconify devuelve prefijo y nombre de un icono Iconify.
func (r IconRef) Iconify() (prefix, name string, ok bool) {
	if r == "" || r.IsCustom() {
		return "", "", false
	}
	return strings.Cut(string(r), ":")
}

func (r IconRef) String() string { return string(r) }
