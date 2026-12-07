package labeling

import "strings"

// Placeholder es una variable sustituible en el texto de una etiqueta.
type Placeholder string

// Placeholders son las 17 variables admitidas en el editor de etiquetas.
var Placeholders = []Placeholder{
	"name", "description", "asset_id", "serial_number", "model_number",
	"manufacturer", "location", "location_path", "tags", "quantity",
	"item_count", "notes", "item_url", "location_url", "asset_url",
	"current_date", "current_time",
}

// IsPlaceholder indica si name es un placeholder admitido.
func IsPlaceholder(name string) bool {
	for _, p := range Placeholders {
		if string(p) == name {
			return true
		}
	}
	return false
}

// RenderText sustituye {{placeholder}} por su valor en values. Los
// placeholders desconocidos o sin valor se dejan tal cual, para que el diseño
// muestre qué falta. No interpreta ninguna otra sintaxis.
func RenderText(tmpl string, values map[Placeholder]string) string {
	var b strings.Builder
	for {
		start := strings.Index(tmpl, "{{")
		if start < 0 {
			b.WriteString(tmpl)
			return b.String()
		}
		end := strings.Index(tmpl[start+2:], "}}")
		if end < 0 {
			b.WriteString(tmpl)
			return b.String()
		}
		end += start + 2
		key := strings.TrimSpace(tmpl[start+2 : end])
		b.WriteString(tmpl[:start])
		if v, ok := values[Placeholder(key)]; ok && IsPlaceholder(key) {
			b.WriteString(v)
		} else {
			b.WriteString(tmpl[start : end+2])
		}
		tmpl = tmpl[end+2:]
	}
}
