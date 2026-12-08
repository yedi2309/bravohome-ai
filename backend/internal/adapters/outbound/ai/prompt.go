// Package ai implementa out.AIEnricher con Google Gemini (generateContent con
// la herramienta google_search) y Google Cloud Vision (WEB_DETECTION).
//
// Defensas OWASP LLM Top 10: el texto del usuario y los datos de terceros
// van delimitados y sin la secuencia delimitadora (LLM01); la respuesta se
// parsea como JSON estricto y se normaliza campo a campo (LLM02/LLM05); las
// fotos sugeridas se descargan con la guardia SSRF (API7); los tamaños y
// plazos están acotados (LLM10). Nada se persiste sin revisión humana.
package ai

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Límites del prompt.
const (
	maxPromptTagsChars = 8000
	maxTagInPrompt     = 64
)

// promptTemplate es la plantilla de la sección 6.1 de la especificación,
// compartida con el sidecar bravohome-ai.
const promptTemplate = `Today is ${today}. You help catalogue items in a home inventory app.
The user describes an item: """${userPrompt}"""

Use Google Search to identify the exact product and find what it costs NEW today in ${COUNTRY}, in ${CURRENCY}.
Prefer ${PREFERRED_SHOP}; otherwise use another well-known shop selling in ${COUNTRY}. Use the price the shop shows today, not the launch price.
Existing tags in the app: ${existingTags}.
Reuse existing tags (exact spelling) when they fit; only invent short new ones when needed.

Reply with ONLY one JSON object and nothing else:
{
  "name": "short product name",
  "description": "1-3 sentences with the key specs, max 900 characters, in the same language as the user's description",
  "manufacturer": "brand",
  "modelNumber": "model / part number or empty string",
  "tags": ["at least 3, at most 6 tags"],
  "price": {"amount": 123.45, "currency": "${CURRENCY}", "store": "shop name", "url": "product page URL"},
  "imageUrls": ["up to 4 direct URLs to product photos (.jpg/.png/.webp), from the manufacturer or a shop"],
  "productPageUrls": ["up to 4 product page URLs"]
}
If you cannot find a price, set "price" to null.`

// promptInput son los valores de la plantilla.
type promptInput struct {
	Today         time.Time
	UserPrompt    string
	Country       string
	Currency      string
	PreferredShop string
	ExistingTags  []string
	Language      string
}

// buildPrompt rellena la plantilla. Todo valor que no controla el operador
// se limpia: sin caracteres de control y sin comillas triples, para que no
// pueda cerrar el delimitador e inyectar instrucciones.
func buildPrompt(in promptInput) string {
	tags := "(none)"
	if t := joinTags(in.ExistingTags); t != "" {
		tags = t
	}
	country := orDefault(cleanInline(in.Country, 64), "the user's country")
	currency := orDefault(cleanInline(in.Currency, 8), "USD")
	shop := orDefault(cleanInline(in.PreferredShop, 64), "amazon")
	r := strings.NewReplacer(
		"${today}", in.Today.UTC().Format("2006-01-02"),
		"${userPrompt}", cleanDelimited(in.UserPrompt),
		"${COUNTRY}", country,
		"${CURRENCY}", currency,
		"${PREFERRED_SHOP}", shop,
		"${existingTags}", tags,
	)
	p := r.Replace(promptTemplate)
	if lang := cleanLanguage(in.Language); lang != "" {
		p += "\nWrite the name, description and tags in this language: " + lang + "."
	}
	return p
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// cleanDelimited deja saltos de línea pero elimina el resto de caracteres de
// control y rompe cualquier secuencia de tres comillas.
func cleanDelimited(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	out := b.String()
	for strings.Contains(out, `""`) {
		out = strings.ReplaceAll(out, `""`, `"`)
	}
	return strings.TrimSpace(out)
}

// cleanInline deja una sola línea sin comillas ni caracteres de control.
func cleanInline(s string, max int) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsControl(r), r == '"', r == '`':
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	return truncateRunes(strings.Join(strings.Fields(b.String()), " "), max)
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:max]))
}

// joinTags une las etiquetas existentes (sin comas internas) hasta un tope
// de caracteres para acotar el prompt.
func joinTags(tags []string) string {
	var b strings.Builder
	for _, t := range tags {
		t = strings.ReplaceAll(cleanInline(t, maxTagInPrompt), ",", " ")
		if t == "" {
			continue
		}
		if b.Len()+len(t)+2 > maxPromptTagsChars {
			break
		}
		if b.Len() > 0 {
			b.WriteString(", ")
		}
		b.WriteString(t)
	}
	return b.String()
}

// cleanLanguage acepta etiquetas de idioma BCP 47 ("es", "pt-BR") o nombres
// simples ("Spanish").
func cleanLanguage(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 35 {
		return ""
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && r != '-' && r != '_' && r != ' ' {
			return ""
		}
	}
	return s
}
