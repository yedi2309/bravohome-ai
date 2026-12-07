package dto

import (
	"strings"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	"github.com/yedi2309/bravohome-ai/backend/internal/shared"
)

// Límites de una consulta de entidades.
const (
	MaxQueryTextLength = 500
	MaxQueryListItems  = 100
)

// OrderField es el campo de ordenación admitido.
type OrderField string

const (
	OrderByName      OrderField = "name"
	OrderByCreatedAt OrderField = "createdAt"
	OrderByUpdatedAt OrderField = "updatedAt"
	OrderByAssetID   OrderField = "assetId"
)

// FieldFilter filtra por campo personalizado "clave=valor".
type FieldFilter struct {
	Name  string
	Value string
}

// RawEntityQuery son los parámetros de GET /entities tal como llegan.
type RawEntityQuery struct {
	Q                string
	Page             int
	PageSize         int
	TagIDs           []vo.ID
	MatchAllTags     bool
	NegateTags       bool
	ParentIDs        []vo.ID
	EntityTypeIDs    []vo.ID
	IsLocation       *bool
	FilterChildren   bool
	OnlyWithPhoto    bool
	OnlyWithoutPhoto bool
	IncludeArchived  bool
	Fields           []string
	OrderBy          string
	OrderDirection   string
}

// EntityQuery es una consulta validada y normalizada.
type EntityQuery struct {
	Text             string
	AssetID          *vo.AssetID
	Page             shared.Page
	TagIDs           []vo.ID
	MatchAllTags     bool
	NegateTags       bool
	ParentIDs        []vo.ID
	EntityTypeIDs    []vo.ID
	IsLocation       *bool
	FilterChildren   bool
	OnlyWithPhoto    bool
	OnlyWithoutPhoto bool
	IncludeArchived  bool
	Fields           []FieldFilter
	OrderBy          OrderField
	Descending       bool
}

// NewEntityQuery valida y normaliza una consulta. "#123" busca por Asset ID.
func NewEntityQuery(r RawEntityQuery) (EntityQuery, error) {
	var v domain.Validator
	q := EntityQuery{
		Text:             strings.TrimSpace(r.Q),
		Page:             shared.NewPage(r.Page, r.PageSize),
		TagIDs:           r.TagIDs,
		MatchAllTags:     r.MatchAllTags,
		NegateTags:       r.NegateTags,
		ParentIDs:        r.ParentIDs,
		EntityTypeIDs:    r.EntityTypeIDs,
		IsLocation:       r.IsLocation,
		FilterChildren:   r.FilterChildren,
		OnlyWithPhoto:    r.OnlyWithPhoto,
		OnlyWithoutPhoto: r.OnlyWithoutPhoto,
		IncludeArchived:  r.IncludeArchived,
	}
	v.Check(len([]rune(q.Text)) <= MaxQueryTextLength, "q", "is too long")
	if strings.HasPrefix(q.Text, "#") {
		if id, err := vo.ParseAssetID(q.Text); err == nil {
			q.AssetID, q.Text = &id, ""
		}
	}
	v.Check(len(r.TagIDs) <= MaxQueryListItems, "tags", "too many values")
	v.Check(len(r.ParentIDs) <= MaxQueryListItems, "parentIds", "too many values")
	v.Check(len(r.EntityTypeIDs) <= MaxQueryListItems, "entityTypeIds", "too many values")
	v.Check(len(r.Fields) <= MaxQueryListItems, "fields", "too many values")
	v.Check(!r.OnlyWithPhoto || !r.OnlyWithoutPhoto, "onlyWithPhoto", "cannot be combined with onlyWithoutPhoto")
	for _, f := range r.Fields {
		name, value, ok := strings.Cut(f, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			v.Add("fields", "must be name=value")
			continue
		}
		q.Fields = append(q.Fields, FieldFilter{Name: name, Value: value})
	}
	switch OrderField(r.OrderBy) {
	case "":
		q.OrderBy = OrderByName
	case OrderByName, OrderByCreatedAt, OrderByUpdatedAt, OrderByAssetID:
		q.OrderBy = OrderField(r.OrderBy)
	default:
		v.Add("orderBy", "must be name, createdAt, updatedAt or assetId")
	}
	switch strings.ToLower(r.OrderDirection) {
	case "", "asc":
	case "desc":
		q.Descending = true
	default:
		v.Add("orderDirection", "must be asc or desc")
	}
	if err := v.Err(); err != nil {
		return EntityQuery{}, err
	}
	return q, nil
}

// FieldIn es un campo personalizado de entrada.
type FieldIn struct {
	ID           *vo.ID
	Name         string
	Description  string
	Type         entity.FieldType
	TextValue    string
	NumberValue  int
	BooleanValue bool
	TimeValue    time.Time
}

// EntityCreateCmd crea una entidad (POST /entities). Solo incluye los campos
// que el cliente puede fijar; GroupID, AssetID y fechas los decide el sistema.
type EntityCreateCmd struct {
	Name          string
	Description   string
	EntityTypeID  vo.ID
	ParentID      *vo.ID
	LocationID    *vo.ID
	Icon          string
	Quantity      float64
	TagIDs        []vo.ID
	Manufacturer  string
	ModelNumber   string
	PurchasePrice float64
	PurchaseFrom  string
}

// EntityUpdateCmd sustituye todos los campos editables (PUT /entities/{id}).
type EntityUpdateCmd struct {
	ID                       vo.ID
	Name                     string
	Description              string
	EntityTypeID             vo.ID
	ParentID                 *vo.ID
	LocationID               *vo.ID
	Icon                     string
	ImportRef                string
	Notes                    string
	Quantity                 float64
	Insured                  bool
	Archived                 bool
	AssetID                  vo.AssetID
	SyncChildEntityLocations bool
	SerialNumber             string
	ModelNumber              string
	Manufacturer             string
	LifetimeWarranty         bool
	WarrantyExpires          vo.DateOnly
	WarrantyDetails          string
	PurchaseDate             vo.DateOnly
	PurchaseFrom             string
	PurchasePrice            float64
	SoldDate                 vo.DateOnly
	SoldTo                   string
	SoldPrice                float64
	SoldNotes                string
	TagIDs                   []vo.ID
	Fields                   []FieldIn
}

// EntityPatchCmd modifica solo los campos presentes (PATCH /entities/{id}).
type EntityPatchCmd struct {
	ID         vo.ID
	Quantity   *float64
	ParentID   **vo.ID
	LocationID **vo.ID
	TagIDs     *[]vo.ID
	Archived   *bool
}

// EntitySummary es la representación de listado.
type EntitySummary struct {
	ID             vo.ID
	AssetID        vo.AssetID
	Name           string
	Description    string
	Icon           string
	IsLocation     bool
	EntityTypeID   vo.ID
	ParentID       *vo.ID
	LocationID     *vo.ID
	Quantity       float64
	Insured        bool
	Archived       bool
	PurchasePrice  float64
	TagIDs         []vo.ID
	ImageID        *vo.ID
	ThumbnailID    *vo.ID
	EffectiveLocID *vo.ID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// EntityOut es la representación completa.
type EntityOut struct {
	EntitySummary
	ImportRef                string
	Notes                    string
	SyncChildEntityLocations bool
	SerialNumber             string
	ModelNumber              string
	Manufacturer             string
	LifetimeWarranty         bool
	WarrantyExpires          vo.DateOnly
	WarrantyDetails          string
	PurchaseDate             vo.DateOnly
	PurchaseFrom             string
	SoldDate                 vo.DateOnly
	SoldTo                   string
	SoldPrice                float64
	SoldNotes                string
	Fields                   []entity.Field
	Attachments              []AttachmentOut
}

// EntityListResult es una página de entidades con el valor total de la
// selección (excluyendo vendidas).
type EntityListResult struct {
	shared.PageResult[EntitySummary]
	TotalPrice float64
}

// TreeNode es un nodo del árbol de ubicaciones (GET /entities/tree).
type TreeNode struct {
	ID         vo.ID
	Name       string
	Icon       string
	IsLocation bool
	Children   []TreeNode
}

// PathItem es un elemento de la miga de pan (GET /entities/{id}/path).
type PathItem struct {
	ID         vo.ID
	Name       string
	IsLocation bool
}

// DuplicateCmd duplica una entidad.
type DuplicateCmd struct {
	ID      vo.ID
	Options entity.DuplicateOptions
}

// FieldValues son los valores distintos de un campo personalizado.
type FieldValues struct {
	Field  string
	Values []string
}
