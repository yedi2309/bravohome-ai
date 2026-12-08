package reporting

import (
	"encoding/json"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Formato de cable del backup (schemaVersion 1). Es un contrato estable e
// independiente de los nombres de los structs de dominio: un cambio aquí
// exige subir transfer.SchemaVersion.

type wireManifest struct {
	SchemaVersion int            `json:"schemaVersion"`
	App           string         `json:"app"`
	AppVersion    string         `json:"appVersion"`
	CreatedAt     time.Time      `json:"createdAt"`
	Counts        map[string]int `json:"counts"`
	Blobs         []string       `json:"blobs"`
}

type wireEntityType struct {
	ID                vo.ID      `json:"id"`
	Name              string     `json:"name"`
	Description       string     `json:"description"`
	IsLocation        bool       `json:"isLocation"`
	Icon              vo.IconRef `json:"icon"`
	DefaultTemplateID *vo.ID     `json:"defaultTemplateId"`
}

type wireTag struct {
	ID          vo.ID      `json:"id"`
	ParentID    *vo.ID     `json:"parentId"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Color       string     `json:"color"`
	Icon        vo.IconRef `json:"icon"`
}

type wireEntity struct {
	ID                       vo.ID       `json:"id"`
	EntityTypeID             vo.ID       `json:"entityTypeId"`
	ParentID                 *vo.ID      `json:"parentId"`
	LocationID               *vo.ID      `json:"locationId"`
	Name                     string      `json:"name"`
	Description              string      `json:"description"`
	Icon                     vo.IconRef  `json:"icon"`
	ImportRef                string      `json:"importRef"`
	Notes                    string      `json:"notes"`
	Quantity                 float64     `json:"quantity"`
	Insured                  bool        `json:"insured"`
	Archived                 bool        `json:"archived"`
	AssetID                  int64       `json:"assetId"`
	SyncChildEntityLocations bool        `json:"syncChildEntityLocations"`
	SerialNumber             string      `json:"serialNumber"`
	ModelNumber              string      `json:"modelNumber"`
	Manufacturer             string      `json:"manufacturer"`
	LifetimeWarranty         bool        `json:"lifetimeWarranty"`
	WarrantyExpires          vo.DateOnly `json:"warrantyExpires"`
	WarrantyDetails          string      `json:"warrantyDetails"`
	PurchaseDate             vo.DateOnly `json:"purchaseDate"`
	PurchaseFrom             string      `json:"purchaseFrom"`
	PurchasePrice            float64     `json:"purchasePrice"`
	SoldDate                 vo.DateOnly `json:"soldDate"`
	SoldTo                   string      `json:"soldTo"`
	SoldPrice                float64     `json:"soldPrice"`
	SoldNotes                string      `json:"soldNotes"`
	CreatedAt                time.Time   `json:"createdAt"`
	UpdatedAt                time.Time   `json:"updatedAt"`
}

type wireField struct {
	ID           vo.ID     `json:"id"`
	OwnerID      vo.ID     `json:"ownerId"` // entidad o plantilla
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Type         string    `json:"type"`
	TextValue    string    `json:"textValue"`
	NumberValue  int       `json:"numberValue"`
	BooleanValue bool      `json:"booleanValue"`
	TimeValue    time.Time `json:"timeValue"`
}

type wireTagLink struct {
	EntityID vo.ID `json:"entityId"`
	TagID    vo.ID `json:"tagId"`
}

type wireTemplate struct {
	ID                      vo.ID   `json:"id"`
	Name                    string  `json:"name"`
	Description             string  `json:"description"`
	Notes                   string  `json:"notes"`
	DefaultQuantity         float64 `json:"defaultQuantity"`
	DefaultInsured          bool    `json:"defaultInsured"`
	DefaultName             string  `json:"defaultName"`
	DefaultDescription      string  `json:"defaultDescription"`
	DefaultManufacturer     string  `json:"defaultManufacturer"`
	DefaultModelNumber      string  `json:"defaultModelNumber"`
	DefaultLifetimeWarranty bool    `json:"defaultLifetimeWarranty"`
	DefaultWarrantyDetails  string  `json:"defaultWarrantyDetails"`
	IncludeWarrantyFields   bool    `json:"includeWarrantyFields"`
	IncludePurchaseFields   bool    `json:"includePurchaseFields"`
	IncludeSoldFields       bool    `json:"includeSoldFields"`
	DefaultTagIDs           []vo.ID `json:"defaultTagIds"`
	DefaultLocationID       *vo.ID  `json:"defaultLocationId"`
}

type wireAttachment struct {
	ID          vo.ID  `json:"id"`
	EntityID    *vo.ID `json:"entityId"`
	ThumbnailID *vo.ID `json:"thumbnailId"`
	Type        string `json:"type"`
	Primary     bool   `json:"primary"`
	Title       string `json:"title"`
	Path        string `json:"path"`
	MimeType    string `json:"mimeType"`
}

type wireMaintenance struct {
	ID            vo.ID       `json:"id"`
	EntityID      vo.ID       `json:"entityId"`
	Date          vo.DateOnly `json:"date"`
	ScheduledDate vo.DateOnly `json:"scheduledDate"`
	Name          string      `json:"name"`
	Description   string      `json:"description"`
	Cost          float64     `json:"cost"`
}

type wireSheet struct {
	PageSize     string  `json:"pageSize"`
	PageWidth    float64 `json:"pageWidth"`
	PageHeight   float64 `json:"pageHeight"`
	Columns      int     `json:"columns"`
	Rows         int     `json:"rows"`
	MarginTop    float64 `json:"marginTop"`
	MarginLeft   float64 `json:"marginLeft"`
	GutterX      float64 `json:"gutterX"`
	GutterY      float64 `json:"gutterY"`
	ShowCutGuide bool    `json:"showCutGuide"`
}

type wireLabelTemplate struct {
	ID           vo.ID           `json:"id"`
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	Width        float64         `json:"width"`
	Height       float64         `json:"height"`
	Preset       string          `json:"preset"`
	IsShared     bool            `json:"isShared"`
	CanvasData   json.RawMessage `json:"canvasData"`
	OutputFormat string          `json:"outputFormat"`
	DPI          int             `json:"dpi"`
	SheetLayout  *wireSheet      `json:"sheetLayout"`
	OffsetX      float64         `json:"offsetX"`
	OffsetY      float64         `json:"offsetY"`
}

// wireTables son las 10 tablas, cada una en data/<tabla>.json.
type wireTables struct {
	EntityTypes    []wireEntityType
	Tags           []wireTag
	Entities       []wireEntity
	EntityFields   []wireField
	TagLinks       []wireTagLink
	Templates      []wireTemplate
	TemplateFields []wireField
	Attachments    []wireAttachment
	Maintenance    []wireMaintenance
	LabelTemplates []wireLabelTemplate
}

// tablePtrs asocia cada tabla de transfer.Tables con su destino.
func (w *wireTables) tablePtrs() map[string]any {
	return map[string]any{
		"entity_types": &w.EntityTypes, "tags": &w.Tags, "entities": &w.Entities, "entity_fields": &w.EntityFields,
		"tag_entities": &w.TagLinks, "entity_templates": &w.Templates, "template_fields": &w.TemplateFields,
		"attachments": &w.Attachments, "maintenance_entries": &w.Maintenance, "label_templates": &w.LabelTemplates,
	}
}

func fieldsToWire(owner vo.ID, fs []entity.Field) []wireField {
	out := make([]wireField, len(fs))
	for i, f := range fs {
		out[i] = wireField{
			ID: f.ID, OwnerID: owner, Name: f.Name, Description: f.Description, Type: string(f.Type),
			TextValue: f.TextValue, NumberValue: f.NumberValue, BooleanValue: f.BooleanValue, TimeValue: f.TimeValue,
		}
	}
	return out
}

func fieldFromWire(f wireField) entity.Field {
	return entity.Field{
		ID: f.ID, Name: f.Name, Description: f.Description, Type: entity.FieldType(f.Type),
		TextValue: f.TextValue, NumberValue: f.NumberValue, BooleanValue: f.BooleanValue, TimeValue: f.TimeValue,
	}
}

// toWire convierte una instantánea al formato de cable.
func toWire(s *transfer.Snapshot) wireTables {
	var w wireTables
	for _, t := range s.EntityTypes {
		w.EntityTypes = append(w.EntityTypes, wireEntityType{
			ID: t.ID, Name: t.Name, Description: t.Description, IsLocation: t.IsLocation, Icon: t.Icon,
			DefaultTemplateID: t.DefaultTemplateID,
		})
	}
	for _, t := range s.Tags {
		w.Tags = append(w.Tags, wireTag{ID: t.ID, ParentID: t.ParentID, Name: t.Name, Description: t.Description, Color: t.Color, Icon: t.Icon})
	}
	for _, e := range s.Entities {
		w.Entities = append(w.Entities, wireEntity{
			ID: e.ID, EntityTypeID: e.TypeID, ParentID: e.ParentID, LocationID: e.LocationID, Name: e.Name,
			Description: e.Description, Icon: e.Icon, ImportRef: e.ImportRef, Notes: e.Notes, Quantity: e.Quantity,
			Insured: e.Insured, Archived: e.Archived, AssetID: e.AssetID.Int64(),
			SyncChildEntityLocations: e.SyncChildEntityLocations, SerialNumber: e.SerialNumber,
			ModelNumber: e.ModelNumber, Manufacturer: e.Manufacturer, LifetimeWarranty: e.Warranty.Lifetime,
			WarrantyExpires: e.Warranty.Expires, WarrantyDetails: e.Warranty.Details, PurchaseDate: e.Purchase.Date,
			PurchaseFrom: e.Purchase.From, PurchasePrice: e.Purchase.Price, SoldDate: e.Sale.Date, SoldTo: e.Sale.To,
			SoldPrice: e.Sale.Price, SoldNotes: e.Sale.Notes, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
		})
		w.EntityFields = append(w.EntityFields, fieldsToWire(e.ID, e.Fields)...)
	}
	for _, l := range s.TagLinks {
		w.TagLinks = append(w.TagLinks, wireTagLink(l))
	}
	for _, t := range s.Templates {
		w.Templates = append(w.Templates, wireTemplate{
			ID: t.ID, Name: t.Name, Description: t.Description, Notes: t.Notes, DefaultQuantity: t.DefaultQuantity,
			DefaultInsured: t.DefaultInsured, DefaultName: t.DefaultName, DefaultDescription: t.DefaultDescription,
			DefaultManufacturer: t.DefaultManufacturer, DefaultModelNumber: t.DefaultModelNumber,
			DefaultLifetimeWarranty: t.DefaultLifetimeWarranty, DefaultWarrantyDetails: t.DefaultWarrantyDetails,
			IncludeWarrantyFields: t.IncludeWarrantyFields, IncludePurchaseFields: t.IncludePurchaseFields,
			IncludeSoldFields: t.IncludeSoldFields, DefaultTagIDs: t.DefaultTagIDs, DefaultLocationID: t.DefaultLocationID,
		})
		w.TemplateFields = append(w.TemplateFields, fieldsToWire(t.ID, t.Fields)...)
	}
	for _, a := range s.Attachments {
		w.Attachments = append(w.Attachments, wireAttachment{
			ID: a.ID, EntityID: a.EntityID, ThumbnailID: a.ThumbnailID, Type: string(a.Type), Primary: a.Primary,
			Title: a.Title, Path: a.Path, MimeType: a.MimeType,
		})
	}
	for _, m := range s.Maintenance {
		w.Maintenance = append(w.Maintenance, wireMaintenance{
			ID: m.ID, EntityID: m.EntityID, Date: m.Date, ScheduledDate: m.ScheduledDate, Name: m.Name,
			Description: m.Description, Cost: m.Cost,
		})
	}
	for _, l := range s.LabelTemplates {
		wl := wireLabelTemplate{
			ID: l.ID, Name: l.Name, Description: l.Description, Width: l.Width, Height: l.Height, Preset: l.Preset,
			IsShared: l.IsShared, OutputFormat: string(l.OutputFormat), DPI: l.DPI, OffsetX: l.OffsetX, OffsetY: l.OffsetY,
		}
		if len(l.CanvasData) > 0 {
			wl.CanvasData = json.RawMessage(l.CanvasData)
		}
		if sl := l.SheetLayout; sl != nil {
			wl.SheetLayout = &wireSheet{
				PageSize: string(sl.PageSize), PageWidth: sl.PageWidth, PageHeight: sl.PageHeight, Columns: sl.Columns,
				Rows: sl.Rows, MarginTop: sl.MarginTop, MarginLeft: sl.MarginLeft, GutterX: sl.GutterX,
				GutterY: sl.GutterY, ShowCutGuide: sl.ShowCutGuide,
			}
		}
		w.LabelTemplates = append(w.LabelTemplates, wl)
	}
	return w
}

// fromWire reconstruye la instantánea. Los campos personalizados cuyo dueño
// no existe se descartan aquí y la validación de Remap detecta el resto.
func fromWire(w *wireTables) transfer.Snapshot {
	var s transfer.Snapshot
	entityFields := map[vo.ID][]entity.Field{}
	for _, f := range w.EntityFields {
		entityFields[f.OwnerID] = append(entityFields[f.OwnerID], fieldFromWire(f))
	}
	templateFields := map[vo.ID][]entity.Field{}
	for _, f := range w.TemplateFields {
		templateFields[f.OwnerID] = append(templateFields[f.OwnerID], fieldFromWire(f))
	}
	for _, t := range w.EntityTypes {
		s.EntityTypes = append(s.EntityTypes, entity.EntityType{
			ID: t.ID, Name: t.Name, Description: t.Description, IsLocation: t.IsLocation, Icon: t.Icon,
			DefaultTemplateID: t.DefaultTemplateID,
		})
	}
	for _, t := range w.Tags {
		s.Tags = append(s.Tags, taxonomy.Tag{ID: t.ID, ParentID: t.ParentID, Name: t.Name, Description: t.Description, Color: t.Color, Icon: t.Icon})
	}
	for _, e := range w.Entities {
		s.Entities = append(s.Entities, entity.Entity{
			ID: e.ID, TypeID: e.EntityTypeID, ParentID: e.ParentID, LocationID: e.LocationID, Name: e.Name,
			Description: e.Description, Icon: e.Icon, ImportRef: e.ImportRef, Notes: e.Notes, Quantity: e.Quantity,
			Insured: e.Insured, Archived: e.Archived, AssetID: vo.AssetID(e.AssetID),
			SyncChildEntityLocations: e.SyncChildEntityLocations, SerialNumber: e.SerialNumber,
			ModelNumber: e.ModelNumber, Manufacturer: e.Manufacturer,
			Warranty: entity.Warranty{Lifetime: e.LifetimeWarranty, Expires: e.WarrantyExpires, Details: e.WarrantyDetails},
			Purchase: entity.Purchase{Date: e.PurchaseDate, From: e.PurchaseFrom, Price: e.PurchasePrice},
			Sale:     entity.Sale{Date: e.SoldDate, To: e.SoldTo, Price: e.SoldPrice, Notes: e.SoldNotes},
			Fields:   entityFields[e.ID], CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
		})
	}
	for _, l := range w.TagLinks {
		s.TagLinks = append(s.TagLinks, transfer.TagLink(l))
	}
	for _, t := range w.Templates {
		s.Templates = append(s.Templates, taxonomy.EntityTemplate{
			ID: t.ID, Name: t.Name, Description: t.Description, Notes: t.Notes, DefaultQuantity: t.DefaultQuantity,
			DefaultInsured: t.DefaultInsured, DefaultName: t.DefaultName, DefaultDescription: t.DefaultDescription,
			DefaultManufacturer: t.DefaultManufacturer, DefaultModelNumber: t.DefaultModelNumber,
			DefaultLifetimeWarranty: t.DefaultLifetimeWarranty, DefaultWarrantyDetails: t.DefaultWarrantyDetails,
			IncludeWarrantyFields: t.IncludeWarrantyFields, IncludePurchaseFields: t.IncludePurchaseFields,
			IncludeSoldFields: t.IncludeSoldFields, DefaultTagIDs: t.DefaultTagIDs, DefaultLocationID: t.DefaultLocationID,
			Fields: templateFields[t.ID],
		})
	}
	for _, a := range w.Attachments {
		s.Attachments = append(s.Attachments, media.Attachment{
			ID: a.ID, EntityID: a.EntityID, ThumbnailID: a.ThumbnailID, Type: media.AttachmentType(a.Type),
			Primary: a.Primary, Title: a.Title, Path: a.Path, MimeType: a.MimeType,
		})
	}
	for _, m := range w.Maintenance {
		s.Maintenance = append(s.Maintenance, maintenance.Entry{
			ID: m.ID, EntityID: m.EntityID, Date: m.Date, ScheduledDate: m.ScheduledDate, Name: m.Name,
			Description: m.Description, Cost: m.Cost,
		})
	}
	for _, l := range w.LabelTemplates {
		lt := labeling.LabelTemplate{
			ID: l.ID, Name: l.Name, Description: l.Description, Width: l.Width, Height: l.Height, Preset: l.Preset,
			IsShared: l.IsShared, OutputFormat: labeling.OutputFormat(l.OutputFormat), DPI: l.DPI,
			OffsetX: l.OffsetX, OffsetY: l.OffsetY,
		}
		if len(l.CanvasData) > 0 && string(l.CanvasData) != "null" {
			lt.CanvasData = []byte(l.CanvasData)
		}
		if sl := l.SheetLayout; sl != nil {
			lt.SheetLayout = &labeling.SheetLayout{
				PageSize: labeling.PageSize(sl.PageSize), PageWidth: sl.PageWidth, PageHeight: sl.PageHeight,
				Columns: sl.Columns, Rows: sl.Rows, MarginTop: sl.MarginTop, MarginLeft: sl.MarginLeft,
				GutterX: sl.GutterX, GutterY: sl.GutterY, ShowCutGuide: sl.ShowCutGuide,
			}
		}
		s.LabelTemplates = append(s.LabelTemplates, lt)
	}
	return s
}
