// Package labeling modela las plantillas de etiquetas imprimibles, su
// maquetación en hoja y los placeholders de texto.
package labeling

import (
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Límites de render e impresión (OWASP API4).
const (
	MaxRenderItems    = 500
	MaxRenderAssets   = 1000
	MaxCopiesPerItem  = 100
	MaxPrintTotal     = 500
	MaxCanvasBytes    = 4 << 20
	MinDPI            = 72
	MaxDPI            = 1200
	MaxDimensionMM    = 1000.0
	MaxNameLength     = 255
	MaxDescriptionLen = 1000
)

// OutputFormat es el formato de salida de una plantilla.
type OutputFormat string

const (
	FormatPNG OutputFormat = "png"
	FormatPDF OutputFormat = "pdf"
)

// Valid indica si el formato es conocido.
func (f OutputFormat) Valid() bool { return f == FormatPNG || f == FormatPDF }

// BarcodeFormat es un formato de código admitido en las etiquetas.
type BarcodeFormat string

// BarcodeFormats son los 7 formatos admitidos.
var BarcodeFormats = []BarcodeFormat{
	"qr", "code128", "code39", "datamatrix", "ean13", "ean8", "upca",
}

// Valid indica si el formato es admitido.
func (f BarcodeFormat) Valid() bool {
	for _, b := range BarcodeFormats {
		if b == f {
			return true
		}
	}
	return false
}

// LabelTemplate es un diseño de etiqueta. Las dimensiones están en mm.
// CanvasData es el JSON de Fabric.js, opaco para el dominio salvo su tamaño.
type LabelTemplate struct {
	ID           vo.ID
	GroupID      vo.TenantID
	OwnerID      vo.ID
	Name         string
	Description  string
	Width        float64
	Height       float64
	Preset       string
	IsShared     bool
	CanvasData   []byte
	OutputFormat OutputFormat
	DPI          int
	SheetLayout  *SheetLayout
	OffsetX      float64
	OffsetY      float64
}

// Validate comprueba la plantilla.
func (t *LabelTemplate) Validate() error {
	var v domain.Validator
	v.Check(!t.GroupID.IsZero(), "groupId", "is required")
	v.Check(!t.OwnerID.IsZero(), "ownerId", "is required")
	v.Check(strings.TrimSpace(t.Name) != "", "name", "is required")
	v.Check(utf8.RuneCountInString(t.Name) <= MaxNameLength, "name", "is too long")
	v.Check(utf8.RuneCountInString(t.Description) <= MaxDescriptionLen, "description", "is too long")
	v.Check(t.Width > 0 && t.Width <= MaxDimensionMM, "width", "must be between 0 and 1000 mm")
	v.Check(t.Height > 0 && t.Height <= MaxDimensionMM, "height", "must be between 0 and 1000 mm")
	v.Check(t.OutputFormat.Valid(), "outputFormat", "must be png or pdf")
	v.Check(t.DPI >= MinDPI && t.DPI <= MaxDPI, "dpi", "must be between 72 and 1200")
	v.Check(len(t.CanvasData) <= MaxCanvasBytes, "canvasData", "exceeds 4 MiB")
	if t.SheetLayout != nil {
		v.Merge("sheetLayout", t.SheetLayout.Validate())
	}
	return v.Err()
}

// VisibleTo indica si el usuario puede ver la plantilla: es suya o está
// compartida en la colección. La pertenencia a la colección la garantiza el
// repositorio filtrando por GroupID.
func (t *LabelTemplate) VisibleTo(user vo.ID) bool { return t.IsShared || t.OwnerID == user }

// EditableBy indica si el usuario puede modificarla: solo su propietario.
func (t *LabelTemplate) EditableBy(user vo.ID) bool { return t.OwnerID == user }

// PageSize es el tamaño de hoja para imprimir varias etiquetas.
type PageSize string

const (
	PageLetter PageSize = "Letter"
	PageA4     PageSize = "A4"
	PageCustom PageSize = "Custom"
)

// SheetLayout maqueta etiquetas en una hoja (mm).
type SheetLayout struct {
	PageSize     PageSize
	PageWidth    float64
	PageHeight   float64
	Columns      int
	Rows         int
	MarginTop    float64
	MarginLeft   float64
	GutterX      float64
	GutterY      float64
	ShowCutGuide bool
}

// Dimensions devuelve el ancho y alto de la hoja en mm.
func (s *SheetLayout) Dimensions() (w, h float64) {
	switch s.PageSize {
	case PageLetter:
		return 215.9, 279.4
	case PageA4:
		return 210, 297
	}
	return s.PageWidth, s.PageHeight
}

// Validate comprueba la maquetación.
func (s *SheetLayout) Validate() error {
	var v domain.Validator
	switch s.PageSize {
	case PageLetter, PageA4:
	case PageCustom:
		v.Check(s.PageWidth > 0 && s.PageWidth <= MaxDimensionMM, "pageWidth", "must be between 0 and 1000 mm")
		v.Check(s.PageHeight > 0 && s.PageHeight <= MaxDimensionMM, "pageHeight", "must be between 0 and 1000 mm")
	default:
		v.Add("pageSize", "must be Letter, A4 or Custom")
	}
	v.Check(s.Columns >= 1 && s.Columns <= 50, "columns", "must be between 1 and 50")
	v.Check(s.Rows >= 1 && s.Rows <= 100, "rows", "must be between 1 and 100")
	v.Check(s.MarginTop >= 0 && s.MarginLeft >= 0, "margin", "must be zero or positive")
	v.Check(s.GutterX >= 0 && s.GutterY >= 0, "gutter", "must be zero or positive")
	return v.Err()
}

// LabelsPerSheet devuelve cuántas etiquetas caben en una hoja.
func (s *SheetLayout) LabelsPerSheet() int { return s.Columns * s.Rows }

// CheckRenderCount valida el número de etiquetas de un render.
func CheckRenderCount(items int) error {
	if items < 1 || items > MaxRenderItems {
		return domain.NewValidation("items", "must be between 1 and 500")
	}
	return nil
}

// CheckAssetRange valida un rango de Asset IDs para imprimir (máximo 1000).
func CheckAssetRange(from, to vo.AssetID) error {
	if from < 1 || to < from {
		return domain.NewValidation("range", "invalid asset ID range")
	}
	if to-from+1 > MaxRenderAssets {
		return domain.NewValidation("range", "cannot exceed 1000 asset IDs")
	}
	return nil
}

// CheckCopies valida copias por ítem (1..100) y el total (máximo 500).
func CheckCopies(copiesPerItem []int) error {
	total := 0
	for _, c := range copiesPerItem {
		if c < 1 || c > MaxCopiesPerItem {
			return domain.NewValidation("copies", "must be between 1 and 100 per item")
		}
		total += c
	}
	if total > MaxPrintTotal {
		return domain.NewValidation("copies", "cannot exceed 500 labels in total")
	}
	return nil
}
