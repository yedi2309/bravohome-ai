// Package taxonomy modela la organización del inventario: etiquetas
// jerárquicas y plantillas de artículos.
package taxonomy

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// MaxTagDepth es la profundidad máxima de la jerarquía de etiquetas
// (una etiqueta raíz tiene profundidad 1).
const MaxTagDepth = 5

// Límites de texto de una etiqueta.
const (
	MaxTagNameLength        = 255
	MaxTagDescriptionLength = 1000
)

var colorRe = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// DefaultTagNames son las etiquetas creadas al inicializar una colección.
var DefaultTagNames = []string{
	"Appliances", "IOT", "Electronics", "Servers", "General", "Important",
}

// Tag es una etiqueta, opcionalmente hija de otra.
type Tag struct {
	ID          vo.ID
	GroupID     vo.TenantID
	ParentID    *vo.ID
	Name        string
	Description string
	Color       string
	Icon        vo.IconRef
}

// Validate comprueba las invariantes locales de la etiqueta.
func (t *Tag) Validate() error {
	var v domain.Validator
	v.Check(!t.GroupID.IsZero(), "groupId", "is required")
	v.Check(strings.TrimSpace(t.Name) != "", "name", "is required")
	v.Check(utf8.RuneCountInString(t.Name) <= MaxTagNameLength, "name", "is too long")
	v.Check(utf8.RuneCountInString(t.Description) <= MaxTagDescriptionLength, "description", "is too long")
	v.Check(t.Color == "" || colorRe.MatchString(t.Color), "color", "must be a hex color like #1B365D")
	if t.ParentID != nil {
		v.Check(*t.ParentID != t.ID, "parentId", "a tag cannot be its own parent")
	}
	return v.Err()
}

// CheckPlacement valida colocar la etiqueta self bajo un padre.
//
//   - ancestry es la cadena de ancestros empezando por el padre propuesto
//     y subiendo hasta la raíz (vacía si no hay padre).
//   - subtreeHeight es la altura del subárbol de self (1 si no tiene hijas).
//
// Rechaza ciclos y cualquier colocación que deje alguna etiqueta del subárbol
// por debajo de MaxTagDepth.
func CheckPlacement(self vo.ID, ancestry []vo.ID, subtreeHeight int) error {
	if slices.Contains(ancestry, self) {
		return domain.NewValidation("parentId", "would create a cycle")
	}
	subtreeHeight = max(subtreeHeight, 1)
	if len(ancestry)+subtreeHeight > MaxTagDepth {
		return domain.NewValidation("parentId", "tag hierarchy cannot be deeper than 5 levels")
	}
	return nil
}

// Ancestors devuelve los ancestros de id (padre primero) a partir del mapa de
// padres de todas las etiquetas de la colección. Se detiene ante un ciclo.
func Ancestors(id vo.ID, parentOf map[vo.ID]vo.ID) []vo.ID {
	var out []vo.ID
	seen := map[vo.ID]struct{}{id: {}}
	for {
		p, ok := parentOf[id]
		if !ok {
			return out
		}
		if _, dup := seen[p]; dup {
			return out
		}
		seen[p] = struct{}{}
		out = append(out, p)
		id = p
	}
}

// SubtreeHeight devuelve la altura del subárbol con raíz en id (1 si es hoja)
// a partir del mapa de padres de todas las etiquetas de la colección.
func SubtreeHeight(id vo.ID, parentOf map[vo.ID]vo.ID) int {
	children := make(map[vo.ID][]vo.ID, len(parentOf))
	for c, p := range parentOf {
		children[p] = append(children[p], c)
	}
	var height func(n vo.ID, depth int, seen map[vo.ID]bool) int
	height = func(n vo.ID, depth int, seen map[vo.ID]bool) int {
		if seen[n] || depth > MaxTagDepth*4 {
			return 0
		}
		seen[n] = true
		h := 1
		for _, c := range children[n] {
			h = max(h, 1+height(c, depth+1, seen))
		}
		return h
	}
	return height(id, 1, map[vo.ID]bool{})
}

// WithAncestors amplía un conjunto de etiquetas con todos sus ancestros, sin
// duplicados y conservando el orden de aparición (herencia visual de tags).
func WithAncestors(ids []vo.ID, parentOf map[vo.ID]vo.ID) []vo.ID {
	seen := make(map[vo.ID]struct{}, len(ids))
	var out []vo.ID
	add := func(id vo.ID) {
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	for _, id := range ids {
		add(id)
		for _, a := range Ancestors(id, parentOf) {
			add(a)
		}
	}
	return out
}
