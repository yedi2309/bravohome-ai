// Package entity modela el inventario unificado: artículos y ubicaciones son
// la misma Entity, diferenciadas por EntityType.IsLocation (ADR-003).
package entity

import (
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// Límites de longitud (DetailsMixin y columnas de texto del esquema).
const (
	MaxNameLength        = 255
	MaxDescriptionLength = 1000
	MaxShortTextLength   = 255
	MaxNotesLength       = 10000
	MaxLongTextLength    = 10000
)

// checkName valida un nombre obligatorio de 1..255 caracteres.
func checkName(v *domain.Validator, field, name string) {
	trimmed := strings.TrimSpace(name)
	v.Check(trimmed != "", field, "is required")
	v.Check(utf8.RuneCountInString(name) <= MaxNameLength, field, "is too long")
}

// checkLen valida una longitud máxima en caracteres.
func checkLen(v *domain.Validator, field, s string, maxLen int) {
	v.Check(utf8.RuneCountInString(s) <= maxLen, field, "is too long")
}
