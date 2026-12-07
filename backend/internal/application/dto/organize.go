package dto

import (
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// TagCmd crea o actualiza una etiqueta.
type TagCmd struct {
	ID          *vo.ID
	ParentID    *vo.ID
	Name        string
	Description string
	Color       string
	Icon        string
}

// TagOut describe una etiqueta.
type TagOut struct {
	ID          vo.ID
	ParentID    *vo.ID
	Name        string
	Description string
	Color       string
	Icon        string
	EntityCount int
}

// EntityTypeCmd crea o actualiza un tipo de entidad.
type EntityTypeCmd struct {
	ID                *vo.ID
	Name              string
	Description       string
	IsLocation        bool
	Icon              string
	DefaultTemplateID *vo.ID
}

// EntityTypeOut describe un tipo de entidad.
type EntityTypeOut struct {
	ID                vo.ID
	Name              string
	Description       string
	IsLocation        bool
	Icon              string
	DefaultTemplateID *vo.ID
}

// TemplateCmd crea o actualiza una plantilla de artículo.
type TemplateCmd struct {
	ID                      *vo.ID
	Name                    string
	Description             string
	Notes                   string
	DefaultQuantity         float64
	DefaultInsured          bool
	DefaultName             string
	DefaultDescription      string
	DefaultManufacturer     string
	DefaultModelNumber      string
	DefaultLifetimeWarranty bool
	DefaultWarrantyDetails  string
	IncludeWarrantyFields   bool
	IncludePurchaseFields   bool
	IncludeSoldFields       bool
	DefaultTagIDs           []vo.ID
	DefaultLocationID       *vo.ID
	Fields                  []FieldIn
}

// TemplateOut describe una plantilla de artículo.
type TemplateOut struct {
	TemplateCmd
	ID vo.ID
}

// CreateFromTemplateCmd crea un artículo desde una plantilla.
type CreateFromTemplateCmd struct {
	TemplateID   vo.ID
	EntityTypeID vo.ID
	Name         string
	ParentID     *vo.ID
}

// MaintenanceCmd crea o actualiza una entrada de mantenimiento.
type MaintenanceCmd struct {
	ID            *vo.ID
	EntityID      vo.ID
	Name          string
	Description   string
	Date          vo.DateOnly
	ScheduledDate vo.DateOnly
	Cost          float64
}

// MaintenanceOut describe una entrada de mantenimiento.
type MaintenanceOut struct {
	ID            vo.ID
	EntityID      vo.ID
	EntityName    string
	Name          string
	Description   string
	Date          vo.DateOnly
	ScheduledDate vo.DateOnly
	Cost          float64
	Status        maintenance.Status
}

// NotifierCmd crea o actualiza un notifier.
type NotifierCmd struct {
	ID       *vo.ID
	Name     string
	URL      string
	IsActive bool
}

// NotifierOut describe un notifier sin exponer credenciales de la URL.
type NotifierOut struct {
	ID          vo.ID
	Name        string
	RedactedURL string
	IsActive    bool
}

// LabelTemplateCmd crea o actualiza una plantilla de etiqueta.
type LabelTemplateCmd struct {
	ID           *vo.ID
	Name         string
	Description  string
	Width        float64
	Height       float64
	Preset       string
	IsShared     bool
	CanvasData   []byte
	OutputFormat labeling.OutputFormat
	DPI          int
	SheetLayout  *labeling.SheetLayout
	OffsetX      float64
	OffsetY      float64
}

// LabelTemplateOut describe una plantilla de etiqueta.
type LabelTemplateOut struct {
	LabelTemplateCmd
	ID      vo.ID
	OwnerID vo.ID
}

// RenderCmd renderiza etiquetas para entidades concretas.
type RenderCmd struct {
	TemplateID   vo.ID
	EntityIDs    []vo.ID
	Format       labeling.OutputFormat
	PageSize     labeling.PageSize
	ShowCutGuide bool
	SkipLabels   int
}

// Validate comprueba los límites de render.
func (c RenderCmd) Validate() error {
	var v domain.Validator
	v.Merge("", labeling.CheckRenderCount(len(c.EntityIDs)))
	v.Check(c.Format.Valid(), "format", "must be png or pdf")
	v.Check(c.SkipLabels >= 0 && c.SkipLabels < 1000, "skipLabels", "is out of range")
	return v.Err()
}

// RenderAssetsCmd renderiza un rango de Asset IDs.
type RenderAssetsCmd struct {
	TemplateID vo.ID
	From       vo.AssetID
	To         vo.AssetID
	PageSize   labeling.PageSize
}

// Validate comprueba el rango.
func (c RenderAssetsCmd) Validate() error { return labeling.CheckAssetRange(c.From, c.To) }

// PrintCmd imprime etiquetas con el comando configurado.
type PrintCmd struct {
	TemplateID vo.ID
	EntityIDs  []vo.ID
	Copies     []int
}

// Validate comprueba ítems y copias.
func (c PrintCmd) Validate() error {
	var v domain.Validator
	v.Merge("", labeling.CheckRenderCount(len(c.EntityIDs)))
	v.Check(len(c.Copies) == len(c.EntityIDs), "copies", "must have one value per entity")
	v.Merge("", labeling.CheckCopies(c.Copies))
	return v.Err()
}

// RenderedLabel es el resultado binario de un render.
type RenderedLabel struct {
	MimeType string
	Data     []byte
}

// LocationIconCmd crea un icono personalizado desde Iconify o desde datos.
type LocationIconCmd struct {
	Iconify string
	Data    string
}

// Validate exige exactamente una fuente.
func (c LocationIconCmd) Validate() error {
	hasIconify, hasData := strings.TrimSpace(c.Iconify) != "", strings.TrimSpace(c.Data) != ""
	if hasIconify == hasData {
		return domain.NewValidation("icon", "provide exactly one of iconify or data")
	}
	if hasIconify {
		if _, err := vo.ParseIconRef(c.Iconify); err != nil {
			return err
		}
	}
	return nil
}
