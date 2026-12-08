package dto

import (
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Límites de la importación CSV (OWASP API4).
const (
	MaxCSVRows      = 50_000
	MaxCSVFields    = 64 // columnas BH.field.* distintas
	MaxCSVPathDepth = 16 // segmentos de una ruta de ubicación
)

// CSVField es un campo personalizado de una fila (columna BH.field.<Name>).
type CSVField struct {
	Name  string
	Value string
}

// InventoryRow es una fila del CSV de inventario BH.*. Las rutas jerárquicas
// (ubicación y cada etiqueta) llegan ya divididas en segmentos, de modo que
// un "/" dentro de un nombre no se confunde con el separador.
type InventoryRow struct {
	// Line es el número de línea en el fichero (para los errores).
	Line            int
	ImportRef       string
	ParentImportRef string
	// URL es BH.url: "/item/<id>" o "/location/<id>". Las filas cuya URL
	// contiene "/location/" se reconstruyen como ubicaciones.
	URL      string
	Location []string
	Tags     [][]string
	AssetID  vo.AssetID

	Name        string
	Description string
	Notes       string
	Quantity    float64
	Insured     bool
	Archived    bool

	Manufacturer string
	ModelNumber  string
	SerialNumber string

	LifetimeWarranty bool
	WarrantyExpires  vo.DateOnly
	WarrantyDetails  string

	PurchaseDate  vo.DateOnly
	PurchaseFrom  string
	PurchasePrice float64

	SoldDate  vo.DateOnly
	SoldTo    string
	SoldPrice float64
	SoldNotes string

	Fields []CSVField
}

// BOMRow es una línea de la lista de materiales valorada.
type BOMRow struct {
	AssetID      vo.AssetID
	Name         string
	Manufacturer string
	ModelNumber  string
	Location     []string
	Quantity     float64
	UnitPrice    float64
	TotalPrice   float64
}

// ImportResult resume una importación CSV.
type ImportResult struct {
	Created int
	Updated int
}

// ThumbnailJob es el mensaje de la cola thumbnails.
type ThumbnailJob struct {
	Tenant       vo.ID
	EntityID     vo.ID
	AttachmentID vo.ID
}

// TransferJob es el mensaje de las colas collection_export/import.
type TransferJob struct {
	Tenant vo.ID
	JobID  vo.ID
	// Actor es quien inició el trabajo (dueño de las plantillas de
	// etiquetas restauradas).
	Actor vo.ID
}
