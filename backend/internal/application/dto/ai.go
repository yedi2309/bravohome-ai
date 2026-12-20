package dto

import (
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
)

// Límites de las peticiones de IA (OWASP LLM10 / API4).
const (
	MaxAIPromptLength   = 2000
	MaxAIExistingTags   = 500
	MaxAITagLength      = 255
	MaxAILanguageLength = 35
)

// AILookupCmd pide una ficha de producto a partir de texto.
type AILookupCmd struct {
	Prompt       string
	Currency     string
	ExistingTags []string
	Language     string
}

// Validate acota tamaños antes de llamar al proveedor.
func (c AILookupCmd) Validate() error {
	var v domain.Validator
	n := utf8.RuneCountInString(strings.TrimSpace(c.Prompt))
	v.Check(n >= 1 && n <= MaxAIPromptLength, "prompt", "must be between 1 and 2000 characters")
	checkAICommon(&v, c.ExistingTags, c.Language)
	return v.Err()
}

// PictureLookupCmd pide una ficha a partir de una foto.
type PictureLookupCmd struct {
	Image        []byte
	MimeType     string
	Currency     string
	ExistingTags []string
	Language     string
}

// Validate acota la imagen (8 MB, solo raster).
func (c PictureLookupCmd) Validate() error {
	var v domain.Validator
	v.Check(len(c.Image) > 0, "image", "is required")
	v.Check(len(c.Image) <= media.MaxAIImageBytes, "image", "exceeds 8 MB")
	v.Check(strings.HasPrefix(c.MimeType, "image/") && c.MimeType != "image/svg+xml", "image", "must be a raster image")
	checkAICommon(&v, c.ExistingTags, c.Language)
	return v.Err()
}

func checkAICommon(v *domain.Validator, tags []string, lang string) {
	v.Check(len(tags) <= MaxAIExistingTags, "existingTags", "too many tags")
	for _, t := range tags {
		if utf8.RuneCountInString(t) > MaxAITagLength {
			v.Add("existingTags", "tag is too long")
			break
		}
	}
	v.Check(len(lang) <= MaxAILanguageLength, "language", "is too long")
}

// AIPrice es el precio propuesto por el modelo.
type AIPrice struct {
	Amount   float64
	Currency string
	Store    string
	URL      string
}

// AIImage es una foto descargada de forma segura, en data URL.
type AIImage struct {
	DataURL string
	Source  string
}

// ProductSuggestion es la ficha propuesta. Nunca se persiste sin que la
// persona la revise y confirme en el formulario (OWASP LLM01).
type ProductSuggestion struct {
	Name         string
	Description  string
	Manufacturer string
	ModelNumber  string
	Tags         []string
	Price        *AIPrice
	Image        *AIImage
	Sources      []string
}

// VisionSummary resume lo que identificó Cloud Vision.
type VisionSummary struct {
	BestGuess string
	Entities  []string
	Pages     []string
}

// PictureSuggestion añade el resultado de Vision. Warning se rellena si Vision
// identificó la foto pero el enriquecimiento con Gemini falló.
type PictureSuggestion struct {
	ProductSuggestion
	Vision  VisionSummary
	Warning string
}

// BarcodeProduct es un producto encontrado por EAN/UPC.
type BarcodeProduct struct {
	Name         string
	Description  string
	Manufacturer string
	ModelNumber  string
	ImageBase64  string
	SearchEngine string
	Barcode      string
}

// Límites de la búsqueda de fotos por descripción.
const (
	MinImageQueryLength = 2
	MaxImageQueryLength = 200
)

// ImageSearchCmd busca fotos de producto a partir de su descripción.
type ImageSearchCmd struct {
	Query    string
	Language string
}

// Validate acota la consulta antes de llamar a los proveedores.
func (c ImageSearchCmd) Validate() error {
	var v domain.Validator
	n := utf8.RuneCountInString(strings.TrimSpace(c.Query))
	v.Check(n >= MinImageQueryLength && n <= MaxImageQueryLength, "query", "must be between 2 and 200 characters")
	v.Check(len(c.Language) <= MaxAILanguageLength, "language", "is too long")
	return v.Err()
}

// ImageCandidate es una foto ya descargada (data URL) que la persona puede
// elegir; nunca se adjunta sin su confirmación.
type ImageCandidate struct {
	ImageBase64 string
	Title       string
	// Source es la página de origen, para atribuir la foto.
	Source string
	// Provider es wikipedia, commons o searxng.
	Provider string
	License  string
}
