package v1

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// --- Peticiones -------------------------------------------------------------------

// FieldRequest es un campo personalizado de entrada.
type FieldRequest struct {
	ID           *vo.ID     `json:"id"`
	Name         string     `json:"name" validate:"required,max=255"`
	Description  string     `json:"description" validate:"max=1000"`
	Type         string     `json:"type" validate:"required,oneof=text number boolean time"`
	TextValue    string     `json:"textValue" validate:"max=10000"`
	NumberValue  int        `json:"numberValue"`
	BooleanValue bool       `json:"booleanValue"`
	TimeValue    *time.Time `json:"timeValue"`
}

func (f FieldRequest) toDTO() dto.FieldIn {
	out := dto.FieldIn{
		ID: f.ID, Name: f.Name, Description: f.Description, Type: entity.FieldType(f.Type),
		TextValue: f.TextValue, NumberValue: f.NumberValue, BooleanValue: f.BooleanValue,
	}
	if f.TimeValue != nil {
		out.TimeValue = f.TimeValue.UTC()
	}
	return out
}

func fieldsToDTO(fs []FieldRequest) []dto.FieldIn {
	out := make([]dto.FieldIn, len(fs))
	for i, f := range fs {
		out[i] = f.toDTO()
	}
	return out
}

// EntityCreateRequest es el cuerpo de POST /entities. Solo admite los
// campos que el cliente puede fijar al crear (OWASP API3).
type EntityCreateRequest struct {
	Name          string   `json:"name" validate:"required,max=255"`
	Description   string   `json:"description" validate:"max=1000"`
	EntityTypeID  vo.ID    `json:"entityTypeId"`
	ParentID      *vo.ID   `json:"parentId"`
	LocationID    *vo.ID   `json:"locationId"`
	Icon          string   `json:"icon" validate:"max=128"`
	Quantity      *float64 `json:"quantity" validate:"omitempty,min=0"`
	TagIDs        []vo.ID  `json:"tagIds" validate:"max=100"`
	Manufacturer  string   `json:"manufacturer" validate:"max=255"`
	ModelNumber   string   `json:"modelNumber" validate:"max=255"`
	PurchasePrice float64  `json:"purchasePrice" validate:"min=0"`
	PurchaseFrom  string   `json:"purchaseFrom" validate:"max=255"`
}

// EntityUpdateRequest es el cuerpo de PUT /entities/{id}.
type EntityUpdateRequest struct {
	Name                     string         `json:"name" validate:"required,max=255"`
	Description              string         `json:"description" validate:"max=1000"`
	EntityTypeID             vo.ID          `json:"entityTypeId"`
	ParentID                 *vo.ID         `json:"parentId"`
	LocationID               *vo.ID         `json:"locationId"`
	Icon                     string         `json:"icon" validate:"max=128"`
	ImportRef                string         `json:"importRef" validate:"max=255"`
	Notes                    string         `json:"notes" validate:"max=10000"`
	Quantity                 float64        `json:"quantity" validate:"min=0"`
	Insured                  bool           `json:"insured"`
	Archived                 bool           `json:"archived"`
	AssetID                  vo.AssetID     `json:"assetId"`
	SyncChildEntityLocations bool           `json:"syncChildEntityLocations"`
	SerialNumber             string         `json:"serialNumber" validate:"max=255"`
	ModelNumber              string         `json:"modelNumber" validate:"max=255"`
	Manufacturer             string         `json:"manufacturer" validate:"max=255"`
	LifetimeWarranty         bool           `json:"lifetimeWarranty"`
	WarrantyExpires          vo.DateOnly    `json:"warrantyExpires"`
	WarrantyDetails          string         `json:"warrantyDetails" validate:"max=10000"`
	PurchaseDate             vo.DateOnly    `json:"purchaseDate"`
	PurchaseFrom             string         `json:"purchaseFrom" validate:"max=255"`
	PurchasePrice            float64        `json:"purchasePrice" validate:"min=0"`
	SoldDate                 vo.DateOnly    `json:"soldDate"`
	SoldTo                   string         `json:"soldTo" validate:"max=255"`
	SoldPrice                float64        `json:"soldPrice" validate:"min=0"`
	SoldNotes                string         `json:"soldNotes" validate:"max=10000"`
	TagIDs                   []vo.ID        `json:"tagIds" validate:"max=100"`
	Fields                   []FieldRequest `json:"fields" validate:"max=200,dive"`
}

// EntityPatchRequest es el cuerpo de PATCH /entities/{id}. Un campo ausente
// no se toca; parentId y locationId admiten null para quitarlos.
type EntityPatchRequest struct {
	Quantity   *float64   `json:"quantity" validate:"omitempty,min=0"`
	ParentID   OptionalID `json:"parentId" swaggertype:"string"`
	LocationID OptionalID `json:"locationId" swaggertype:"string"`
	TagIDs     *[]vo.ID   `json:"tagIds" validate:"omitempty,max=100"`
	Archived   *bool      `json:"archived"`
}

// OptionalID distingue un ID ausente de uno explícitamente null.
type OptionalID struct {
	Set   bool
	Value *vo.ID
}

// UnmarshalJSON marca el campo como presente.
func (o *OptionalID) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var id vo.ID
	if len(b) < 2 || b[0] != '"' || b[len(b)-1] != '"' {
		return domain.NewValidation("id", "must be a UUID or null")
	}
	if err := id.UnmarshalText(b[1 : len(b)-1]); err != nil {
		return err
	}
	o.Value = &id
	return nil
}

func (o OptionalID) ptr() **vo.ID {
	if !o.Set {
		return nil
	}
	v := o.Value
	return &v
}

// DuplicateRequest es el cuerpo de POST /entities/{id}/duplicate.
type DuplicateRequest struct {
	CopyMaintenance  bool   `json:"copyMaintenance"`
	CopyAttachments  bool   `json:"copyAttachments"`
	CopyCustomFields bool   `json:"copyCustomFields"`
	CopyPrefix       string `json:"copyPrefix" validate:"max=64"`
}

// --- Respuestas -------------------------------------------------------------------

// EntitySummaryResponse es una entidad en un listado.
type EntitySummaryResponse struct {
	ID                  vo.ID      `json:"id"`
	AssetID             vo.AssetID `json:"assetId"`
	Name                string     `json:"name"`
	Description         string     `json:"description"`
	Icon                string     `json:"icon"`
	IsLocation          bool       `json:"isLocation"`
	EntityTypeID        vo.ID      `json:"entityTypeId"`
	ParentID            *vo.ID     `json:"parentId"`
	LocationID          *vo.ID     `json:"locationId"`
	EffectiveLocationID *vo.ID     `json:"effectiveLocationId"`
	Quantity            float64    `json:"quantity"`
	Insured             bool       `json:"insured"`
	Archived            bool       `json:"archived"`
	PurchasePrice       float64    `json:"purchasePrice"`
	TagIDs              []vo.ID    `json:"tagIds"`
	ImageID             *vo.ID     `json:"imageId"`
	ThumbnailID         *vo.ID     `json:"thumbnailId"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
}

// FieldResponse es un campo personalizado.
type FieldResponse struct {
	ID           vo.ID      `json:"id"`
	Name         string     `json:"name"`
	Description  string     `json:"description"`
	Type         string     `json:"type"`
	TextValue    string     `json:"textValue"`
	NumberValue  int        `json:"numberValue"`
	BooleanValue bool       `json:"booleanValue"`
	TimeValue    *time.Time `json:"timeValue"`
}

// AttachmentResponse describe un adjunto.
type AttachmentResponse struct {
	ID          vo.ID                `json:"id"`
	Type        media.AttachmentType `json:"type"`
	Primary     bool                 `json:"primary"`
	Title       string               `json:"title"`
	MimeType    string               `json:"mimeType"`
	ThumbnailID *vo.ID               `json:"thumbnailId"`
}

// EntityResponse es la representación completa de una entidad.
type EntityResponse struct {
	EntitySummaryResponse
	ImportRef                string               `json:"importRef"`
	Notes                    string               `json:"notes"`
	SyncChildEntityLocations bool                 `json:"syncChildEntityLocations"`
	SerialNumber             string               `json:"serialNumber"`
	ModelNumber              string               `json:"modelNumber"`
	Manufacturer             string               `json:"manufacturer"`
	LifetimeWarranty         bool                 `json:"lifetimeWarranty"`
	WarrantyExpires          vo.DateOnly          `json:"warrantyExpires"`
	WarrantyDetails          string               `json:"warrantyDetails"`
	PurchaseDate             vo.DateOnly          `json:"purchaseDate"`
	PurchaseFrom             string               `json:"purchaseFrom"`
	SoldDate                 vo.DateOnly          `json:"soldDate"`
	SoldTo                   string               `json:"soldTo"`
	SoldPrice                float64              `json:"soldPrice"`
	SoldNotes                string               `json:"soldNotes"`
	Fields                   []FieldResponse      `json:"fields"`
	Attachments              []AttachmentResponse `json:"attachments"`
}

// EntityListResponse es una página de entidades.
type EntityListResponse struct {
	Items      []EntitySummaryResponse `json:"items"`
	Page       int                     `json:"page"`
	PageSize   int                     `json:"pageSize"`
	Total      int                     `json:"total"`
	TotalPrice float64                 `json:"totalPrice"`
}

// TreeNodeResponse es un nodo del árbol.
type TreeNodeResponse struct {
	ID         vo.ID              `json:"id"`
	Name       string             `json:"name"`
	Icon       string             `json:"icon"`
	IsLocation bool               `json:"isLocation"`
	Children   []TreeNodeResponse `json:"children"`
}

// PathItemResponse es un elemento de la miga de pan.
type PathItemResponse struct {
	ID         vo.ID  `json:"id"`
	Name       string `json:"name"`
	IsLocation bool   `json:"isLocation"`
}

// FieldValuesResponse son los valores de un campo personalizado.
type FieldValuesResponse struct {
	Field  string   `json:"field"`
	Values []string `json:"values"`
}

func summaryResponse(s dto.EntitySummary) EntitySummaryResponse {
	return EntitySummaryResponse{
		ID: s.ID, AssetID: s.AssetID, Name: s.Name, Description: s.Description, Icon: s.Icon,
		IsLocation: s.IsLocation, EntityTypeID: s.EntityTypeID, ParentID: s.ParentID, LocationID: s.LocationID,
		EffectiveLocationID: s.EffectiveLocID, Quantity: s.Quantity, Insured: s.Insured, Archived: s.Archived,
		PurchasePrice: s.PurchasePrice, TagIDs: orEmpty(s.TagIDs), ImageID: s.ImageID, ThumbnailID: s.ThumbnailID,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

func fieldResponses(fs []entity.Field) []FieldResponse {
	out := make([]FieldResponse, len(fs))
	for i, f := range fs {
		out[i] = FieldResponse{
			ID: f.ID, Name: f.Name, Description: f.Description, Type: string(f.Type),
			TextValue: f.TextValue, NumberValue: f.NumberValue, BooleanValue: f.BooleanValue,
		}
		if !f.TimeValue.IsZero() {
			t := f.TimeValue
			out[i].TimeValue = &t
		}
	}
	return out
}

func entityResponse(e dto.EntityOut) EntityResponse {
	atts := make([]AttachmentResponse, len(e.Attachments))
	for i, a := range e.Attachments {
		atts[i] = AttachmentResponse{ID: a.ID, Type: a.Type, Primary: a.Primary, Title: a.Title, MimeType: a.MimeType, ThumbnailID: a.ThumbnailID}
	}
	return EntityResponse{
		EntitySummaryResponse: summaryResponse(e.EntitySummary), ImportRef: e.ImportRef, Notes: e.Notes,
		SyncChildEntityLocations: e.SyncChildEntityLocations, SerialNumber: e.SerialNumber, ModelNumber: e.ModelNumber,
		Manufacturer: e.Manufacturer, LifetimeWarranty: e.LifetimeWarranty, WarrantyExpires: e.WarrantyExpires,
		WarrantyDetails: e.WarrantyDetails, PurchaseDate: e.PurchaseDate, PurchaseFrom: e.PurchaseFrom,
		SoldDate: e.SoldDate, SoldTo: e.SoldTo, SoldPrice: e.SoldPrice, SoldNotes: e.SoldNotes,
		Fields: fieldResponses(e.Fields), Attachments: atts,
	}
}

func treeResponse(ns []dto.TreeNode) []TreeNodeResponse {
	out := make([]TreeNodeResponse, len(ns))
	for i, n := range ns {
		out[i] = TreeNodeResponse{ID: n.ID, Name: n.Name, Icon: n.Icon, IsLocation: n.IsLocation, Children: treeResponse(n.Children)}
	}
	return out
}

// --- Controladores ----------------------------------------------------------------

// entityQuery traduce los parámetros de GET /entities.
func entityQuery(r *http.Request) (dto.EntityQuery, error) {
	q := r.URL.Query()
	var v domain.Validator
	raw := dto.RawEntityQuery{
		Q:                q.Get("q"),
		Page:             queryInt(q, "page", &v),
		PageSize:         queryInt(q, "pageSize", &v),
		TagIDs:           queryIDs(q, "tags", &v),
		MatchAllTags:     queryBool(q, "matchAllTags", &v),
		NegateTags:       queryBool(q, "negateTags", &v),
		ParentIDs:        queryIDs(q, "parentIds", &v),
		EntityTypeIDs:    queryIDs(q, "entityTypeIds", &v),
		IsLocation:       queryBoolPtr(q, "isLocation", &v),
		FilterChildren:   queryBool(q, "filterChildren", &v),
		OnlyWithPhoto:    queryBool(q, "onlyWithPhoto", &v),
		OnlyWithoutPhoto: queryBool(q, "onlyWithoutPhoto", &v),
		IncludeArchived:  queryBool(q, "includeArchived", &v),
		Fields:           queryList(q, "fields"),
		OrderBy:          q.Get("orderBy"),
		OrderDirection:   q.Get("orderDirection"),
	}
	if err := v.Err(); err != nil {
		return dto.EntityQuery{}, err
	}
	return dto.NewEntityQuery(raw)
}

// HandleEntitiesList godoc
//
//	@Summary	Buscar y filtrar entidades
//	@Tags		Entities
//	@Produce	json
//	@Param		q					query		string		false	"Texto libre; #123 busca por Asset ID"
//	@Param		page				query		int			false	"Página (desde 1)"
//	@Param		pageSize			query		int			false	"Tamaño de página"
//	@Param		tags				query		[]string	false	"IDs de etiqueta"
//	@Param		matchAllTags		query		bool		false	"Exigir todas las etiquetas"
//	@Param		negateTags			query		bool		false	"Excluir las etiquetas"
//	@Param		parentIds			query		[]string	false	"IDs de padre o ubicación"
//	@Param		entityTypeIds		query		[]string	false	"IDs de tipo"
//	@Param		isLocation			query		bool		false	"Solo ubicaciones o solo artículos"
//	@Param		filterChildren		query		bool		false	"Ocultar sub-artículos"
//	@Param		onlyWithPhoto		query		bool		false	"Solo con foto"
//	@Param		onlyWithoutPhoto	query		bool		false	"Solo sin foto"
//	@Param		includeArchived		query		bool		false	"Incluir archivadas"
//	@Param		fields				query		[]string	false	"Campos personalizados clave=valor"
//	@Param		orderBy				query		string		false	"name|createdAt|updatedAt|assetId"
//	@Param		orderDirection		query		string		false	"asc|desc"
//	@Success	200					{object}	EntityListResponse
//	@Failure	400					{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities [get]
func (c *Controller) HandleEntitiesList(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	q, err := entityQuery(r)
	if err != nil {
		return err
	}
	res, err := c.Entities.Search(r.Context(), a, q)
	if err != nil {
		return err
	}
	items := make([]EntitySummaryResponse, len(res.Items))
	for i, s := range res.Items {
		items[i] = summaryResponse(s)
	}
	web.JSON(w, http.StatusOK, EntityListResponse{
		Items: items, Page: res.Page, PageSize: res.PageSize, Total: res.Total, TotalPrice: res.TotalPrice,
	})
	return nil
}

// HandleEntityCreate godoc
//
//	@Summary	Crear un artículo o una ubicación
//	@Tags		Entities
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		EntityCreateRequest	true	"Entidad"
//	@Success	201		{object}	EntityResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities [post]
func (c *Controller) HandleEntityCreate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req EntityCreateRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	qty := 1.0
	if req.Quantity != nil {
		qty = *req.Quantity
	}
	e, err := c.Entities.Create(r.Context(), a, dto.EntityCreateCmd{
		Name: req.Name, Description: req.Description, EntityTypeID: req.EntityTypeID, ParentID: req.ParentID,
		LocationID: req.LocationID, Icon: req.Icon, Quantity: qty, TagIDs: req.TagIDs,
		Manufacturer: req.Manufacturer, ModelNumber: req.ModelNumber, PurchasePrice: req.PurchasePrice, PurchaseFrom: req.PurchaseFrom,
	})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusCreated, entityResponse(e))
	return nil
}

// HandleEntityGet godoc
//
//	@Summary	Obtener una entidad
//	@Tags		Entities
//	@Produce	json
//	@Param		id	path		string	true	"ID de la entidad"
//	@Success	200	{object}	EntityResponse
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/{id} [get]
func (c *Controller) HandleEntityGet(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	e, err := c.Entities.Get(r.Context(), a, id)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, entityResponse(e))
	return nil
}

// HandleEntityUpdate godoc
//
//	@Summary	Sustituir los campos editables de una entidad
//	@Tags		Entities
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string				true	"ID de la entidad"
//	@Param		payload	body		EntityUpdateRequest	true	"Entidad"
//	@Success	200		{object}	EntityResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Failure	404		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/{id} [put]
func (c *Controller) HandleEntityUpdate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req EntityUpdateRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	e, err := c.Entities.Update(r.Context(), a, dto.EntityUpdateCmd{
		ID: id, Name: req.Name, Description: req.Description, EntityTypeID: req.EntityTypeID,
		ParentID: req.ParentID, LocationID: req.LocationID, Icon: req.Icon, ImportRef: req.ImportRef,
		Notes: req.Notes, Quantity: req.Quantity, Insured: req.Insured, Archived: req.Archived,
		AssetID: req.AssetID, SyncChildEntityLocations: req.SyncChildEntityLocations,
		SerialNumber: req.SerialNumber, ModelNumber: req.ModelNumber, Manufacturer: req.Manufacturer,
		LifetimeWarranty: req.LifetimeWarranty, WarrantyExpires: req.WarrantyExpires, WarrantyDetails: req.WarrantyDetails,
		PurchaseDate: req.PurchaseDate, PurchaseFrom: req.PurchaseFrom, PurchasePrice: req.PurchasePrice,
		SoldDate: req.SoldDate, SoldTo: req.SoldTo, SoldPrice: req.SoldPrice, SoldNotes: req.SoldNotes,
		TagIDs: req.TagIDs, Fields: fieldsToDTO(req.Fields),
	})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, entityResponse(e))
	return nil
}

// HandleEntityPatch godoc
//
//	@Summary	Modificar parcialmente una entidad
//	@Tags		Entities
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string				true	"ID de la entidad"
//	@Param		payload	body		EntityPatchRequest	true	"Campos a cambiar"
//	@Success	200		{object}	EntityResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Failure	404		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/{id} [patch]
func (c *Controller) HandleEntityPatch(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req EntityPatchRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	e, err := c.Entities.Patch(r.Context(), a, dto.EntityPatchCmd{
		ID: id, Quantity: req.Quantity, ParentID: req.ParentID.ptr(), LocationID: req.LocationID.ptr(),
		TagIDs: req.TagIDs, Archived: req.Archived,
	})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, entityResponse(e))
	return nil
}

// HandleEntityDelete godoc
//
//	@Summary	Borrar una entidad
//	@Tags		Entities
//	@Param		id	path	string	true	"ID de la entidad"
//	@Success	204
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/{id} [delete]
func (c *Controller) HandleEntityDelete(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.Entities.Delete(r.Context(), a, id); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// HandleEntityDuplicate godoc
//
//	@Summary	Duplicar una entidad
//	@Tags		Entities
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string				true	"ID de la entidad"
//	@Param		payload	body		DuplicateRequest	true	"Opciones"
//	@Success	201		{object}	EntityResponse
//	@Failure	404		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/{id}/duplicate [post]
func (c *Controller) HandleEntityDuplicate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req DuplicateRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	e, err := c.Entities.Duplicate(r.Context(), a, dto.DuplicateCmd{ID: id, Options: entity.DuplicateOptions{
		CopyMaintenance: req.CopyMaintenance, CopyAttachments: req.CopyAttachments,
		CopyCustomFields: req.CopyCustomFields, CopyPrefix: req.CopyPrefix,
	}})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusCreated, entityResponse(e))
	return nil
}

// HandleEntityPath godoc
//
//	@Summary	Miga de pan desde la raíz
//	@Tags		Entities
//	@Produce	json
//	@Param		id	path		string	true	"ID de la entidad"
//	@Success	200	{array}		PathItemResponse
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/{id}/path [get]
func (c *Controller) HandleEntityPath(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	items, err := c.Entities.Path(r.Context(), a, id)
	if err != nil {
		return err
	}
	out := make([]PathItemResponse, len(items))
	for i, p := range items {
		out[i] = PathItemResponse{ID: p.ID, Name: p.Name, IsLocation: p.IsLocation}
	}
	web.JSON(w, http.StatusOK, out)
	return nil
}

// HandleEntityTree godoc
//
//	@Summary	Árbol de ubicaciones
//	@Tags		Entities
//	@Produce	json
//	@Param		withItems	query		bool	false	"Incluir artículos"
//	@Success	200			{array}		TreeNodeResponse
//	@Security	Bearer
//	@Router		/v1/entities/tree [get]
func (c *Controller) HandleEntityTree(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var v domain.Validator
	withItems := queryBool(r.URL.Query(), "withItems", &v)
	if err := v.Err(); err != nil {
		return err
	}
	nodes, err := c.Entities.Tree(r.Context(), a, withItems)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, treeResponse(nodes))
	return nil
}

// HandleEntityFields godoc
//
//	@Summary	Nombres de campos personalizados
//	@Tags		Entities
//	@Produce	json
//	@Success	200	{array}	string
//	@Security	Bearer
//	@Router		/v1/entities/fields [get]
func (c *Controller) HandleEntityFields(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	names, err := c.Entities.FieldNames(r.Context(), a)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, orEmpty(names))
	return nil
}

// HandleEntityFieldValues godoc
//
//	@Summary	Valores de un campo personalizado
//	@Tags		Entities
//	@Produce	json
//	@Param		field	query		string	true	"Nombre del campo"
//	@Success	200		{object}	FieldValuesResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/fields/values [get]
func (c *Controller) HandleEntityFieldValues(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	fv, err := c.Entities.FieldValues(r.Context(), a, r.URL.Query().Get("field"))
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, FieldValuesResponse{Field: fv.Field, Values: orEmpty(fv.Values)})
	return nil
}

// HandleAsset godoc
//
//	@Summary	Resolver un Asset ID
//	@Tags		Entities
//	@Produce	json
//	@Param		id	path		string	true	"Asset ID (000-001 o 1)"
//	@Success	200	{object}	EntityListResponse
//	@Failure	400	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/assets/{id} [get]
func (c *Controller) HandleAsset(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	asset, err := vo.ParseAssetID(chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	items, err := c.Entities.ResolveAsset(r.Context(), a, asset)
	if err != nil {
		return err
	}
	out := make([]EntitySummaryResponse, len(items))
	for i, s := range items {
		out[i] = summaryResponse(s)
	}
	web.JSON(w, http.StatusOK, EntityListResponse{Items: out, Page: 1, PageSize: len(out), Total: len(out)})
	return nil
}
