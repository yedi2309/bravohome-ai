package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Límites de la ficha normalizada.
const (
	maxNameLen        = 255
	maxDescriptionLen = 1000
	maxShortLen       = 255
	maxTags           = 6
	maxTagLen         = 64
	maxURLs           = 4
	maxSources        = 8
	maxPrice          = 1e9
	maxResponseText   = 64 << 10
)

// errInvalidResponse indica que el modelo no devolvió una ficha válida.
var errInvalidResponse = fmt.Errorf("%w: invalid AI response", out.ErrUpstream)

// rawProduct es el JSON que pide el prompt. Los tipos son estrictos: un
// campo con otro tipo invalida la respuesta. Solo el importe admite número
// o texto numérico, porque los modelos a veces lo entrecomillan.
type rawProduct struct {
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	Manufacturer    string    `json:"manufacturer"`
	ModelNumber     string    `json:"modelNumber"`
	Tags            []string  `json:"tags"`
	Price           *rawPrice `json:"price"`
	ImageURLs       []string  `json:"imageUrls"`
	ProductPageURLs []string  `json:"productPageUrls"`
}

type rawPrice struct {
	Amount   json.RawMessage `json:"amount"`
	Currency string          `json:"currency"`
	Store    string          `json:"store"`
	URL      string          `json:"url"`
}

// parsed es la ficha normalizada junto con las URLs candidatas.
type parsed struct {
	product   dto.ProductSuggestion
	imageURLs []string
	pageURLs  []string
}

// extractJSON localiza el primer objeto JSON del texto: admite bloques
// ```json y texto alrededor, pero el objeto debe ser JSON válido completo.
func extractJSON(text string) ([]byte, error) {
	if len(text) > maxResponseText {
		return nil, errInvalidResponse
	}
	start := strings.IndexByte(text, '{')
	if start < 0 {
		return nil, errInvalidResponse
	}
	dec := json.NewDecoder(strings.NewReader(text[start:]))
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return nil, errInvalidResponse
	}
	return raw, nil
}

// parseProduct convierte el texto del modelo en una ficha normalizada.
func parseProduct(text string, existingTags []string, defaultCurrency string) (parsed, error) {
	raw, err := extractJSON(text)
	if err != nil {
		return parsed{}, err
	}
	var rp rawProduct
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&rp); err != nil {
		return parsed{}, errInvalidResponse
	}
	p := dto.ProductSuggestion{
		Name:         cleanText(rp.Name, maxNameLen, false),
		Description:  cleanText(rp.Description, maxDescriptionLen, true),
		Manufacturer: cleanText(rp.Manufacturer, maxShortLen, false),
		ModelNumber:  cleanText(rp.ModelNumber, maxShortLen, false),
		Tags:         normalizeTags(rp.Tags, existingTags),
	}
	if p.Name == "" {
		return parsed{}, errInvalidResponse
	}
	if rp.Price != nil {
		price, err := normalizePrice(rp.Price, defaultCurrency)
		if err != nil {
			return parsed{}, err
		}
		p.Price = price
	}
	res := parsed{product: p, imageURLs: safeURLs(rp.ImageURLs, maxURLs), pageURLs: safeURLs(rp.ProductPageURLs, maxURLs)}
	return res, nil
}

// cleanText elimina caracteres de control (salvo saltos de línea si
// multiline), recorta espacios y trunca.
func cleanText(s string, max int, multiline bool) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case multiline && r == '\n':
			b.WriteRune(r)
		case unicode.IsControl(r) || r == ' ' || r == ' ':
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	out := b.String()
	if !multiline {
		out = strings.Join(strings.Fields(out), " ")
	}
	return truncateRunes(strings.TrimSpace(out), max)
}

// normalizeTags limpia, deduplica (sin distinguir mayúsculas) y reutiliza la
// grafía exacta de las etiquetas existentes; como mucho 6.
func normalizeTags(tags, existing []string) []string {
	known := make(map[string]string, len(existing))
	for _, e := range existing {
		known[strings.ToLower(strings.TrimSpace(e))] = e
	}
	seen := map[string]bool{}
	out := []string{}
	for _, t := range tags {
		t = cleanText(t, maxTagLen, false)
		key := strings.ToLower(t)
		if t == "" || seen[key] {
			continue
		}
		seen[key] = true
		if e, ok := known[key]; ok {
			t = e
		}
		out = append(out, t)
		if len(out) == maxTags {
			break
		}
	}
	return out
}

func normalizePrice(rp *rawPrice, defaultCurrency string) (*dto.AIPrice, error) {
	amount, ok, err := parseAmount(rp.Amount)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	cur := strings.ToUpper(strings.TrimSpace(rp.Currency))
	if !isCurrencyCode(cur) {
		cur = strings.ToUpper(defaultCurrency)
	}
	p := &dto.AIPrice{Amount: amount, Currency: cur, Store: cleanText(rp.Store, maxShortLen, false)}
	if u, ok := webfetch.SafeURL(rp.URL); ok {
		p.URL = u.String()
	}
	return p, nil
}

// parseAmount acepta un número o un texto numérico ("1.299,00" o
// "1,299.00"); null o vacío significa sin precio. Redondea a 2 decimales.
func parseAmount(raw json.RawMessage) (float64, bool, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, false, nil
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		var str string
		if json.Unmarshal(raw, &str) != nil {
			return 0, false, errInvalidResponse
		}
		f, ok := parseLocaleNumber(str)
		if !ok {
			return 0, false, nil
		}
		v = f
	}
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > maxPrice {
		return 0, false, errInvalidResponse
	}
	return math.Round(v*100) / 100, true, nil
}

func parseLocaleNumber(s string) (float64, bool) {
	s = strings.TrimSpace(strings.Trim(s, "€$£¥ "))
	if s == "" {
		return 0, false
	}
	lastDot, lastComma := strings.LastIndexByte(s, '.'), strings.LastIndexByte(s, ',')
	switch {
	case lastComma > lastDot: // 1.299,00
		s = strings.ReplaceAll(s, ".", "")
		s = strings.Replace(s, ",", ".", 1)
	default: // 1,299.00
		s = strings.ReplaceAll(s, ",", "")
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

func isCurrencyCode(s string) bool {
	if len(s) != 3 {
		return false
	}
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

// safeURLs filtra las URLs http(s) válidas, sin repetir y hasta max.
func safeURLs(in []string, max int) []string {
	var out []string
	seen := map[string]bool{}
	for _, raw := range in {
		u, ok := webfetch.SafeURL(raw)
		if !ok || seen[u.String()] {
			continue
		}
		seen[u.String()] = true
		out = append(out, u.String())
		if len(out) == max {
			break
		}
	}
	return out
}
