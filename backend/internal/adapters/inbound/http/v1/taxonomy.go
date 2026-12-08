package v1

import (
	"net/http"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// --- Tipos de entidad -------------------------------------------------------------

// EntityTypeRequest es el cuerpo de POST/PUT /entity-types.
type EntityTypeRequest struct {
	Name              string `json:"name" validate:"required,max=255"`
	Description       string `json:"description" validate:"max=1000"`
	IsLocation        bool   `json:"isLocation"`
	Icon              string `json:"icon" validate:"max=128"`
	DefaultTemplateID *vo.ID `json:"defaultTemplateId"`
}

// EntityTypeResponse describe un tipo.
type EntityTypeResponse struct {
	ID                vo.ID  `json:"id"`
	Name              string `json:"name"`
	Description       string `json:"description"`
	IsLocation        bool   `json:"isLocation"`
	Icon              string `json:"icon"`
	DefaultTemplateID *vo.ID `json:"defaultTemplateId"`
}

func (req EntityTypeRequest) cmd(id *vo.ID) dto.EntityTypeCmd {
	return dto.EntityTypeCmd{
		ID: id, Name: req.Name, Description: req.Description, IsLocation: req.IsLocation,
		Icon: req.Icon, DefaultTemplateID: req.DefaultTemplateID,
	}
}

// HandleEntityTypesList godoc
//
//	@Summary	Tipos de entidad
//	@Tags		EntityTypes
//	@Produce	json
//	@Success	200	{array}	EntityTypeResponse
//	@Security	Bearer
//	@Router		/v1/entity-types [get]
func (c *Controller) HandleEntityTypesList(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	ts, err := c.Taxonomy.EntityTypes(r.Context(), a)
	if err != nil {
		return err
	}
	out := make([]EntityTypeResponse, len(ts))
	for i, t := range ts {
		out[i] = EntityTypeResponse(t)
	}
	web.JSON(w, http.StatusOK, out)
	return nil
}

func (c *Controller) saveEntityType(w http.ResponseWriter, r *http.Request, id *vo.ID, status int) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req EntityTypeRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	t, err := c.Taxonomy.SaveEntityType(r.Context(), a, req.cmd(id))
	if err != nil {
		return err
	}
	web.JSON(w, status, EntityTypeResponse(t))
	return nil
}

// HandleEntityTypeCreate godoc
//
//	@Summary	Crear un tipo de entidad
//	@Tags		EntityTypes
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		EntityTypeRequest	true	"Tipo"
//	@Success	201		{object}	EntityTypeResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entity-types [post]
func (c *Controller) HandleEntityTypeCreate(w http.ResponseWriter, r *http.Request) error {
	return c.saveEntityType(w, r, nil, http.StatusCreated)
}

// HandleEntityTypeUpdate godoc
//
//	@Summary	Editar un tipo de entidad
//	@Tags		EntityTypes
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string				true	"ID del tipo"
//	@Param		payload	body		EntityTypeRequest	true	"Tipo"
//	@Success	200		{object}	EntityTypeResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Failure	404		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entity-types/{id} [put]
func (c *Controller) HandleEntityTypeUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return c.saveEntityType(w, r, &id, http.StatusOK)
}

// HandleEntityTypeDelete godoc
//
//	@Summary	Borrar un tipo sin entidades
//	@Tags		EntityTypes
//	@Param		id	path	string	true	"ID del tipo"
//	@Success	204
//	@Failure	404	{object}	web.ErrorBody
//	@Failure	409	{object}	web.ErrorBody	"Tipo en uso"
//	@Security	Bearer
//	@Router		/v1/entity-types/{id} [delete]
func (c *Controller) HandleEntityTypeDelete(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.Taxonomy.DeleteEntityType(r.Context(), a, id); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// --- Etiquetas --------------------------------------------------------------------

// TagRequest es el cuerpo de POST/PUT /tags.
type TagRequest struct {
	ParentID    *vo.ID `json:"parentId"`
	Name        string `json:"name" validate:"required,max=255"`
	Description string `json:"description" validate:"max=1000"`
	Color       string `json:"color" validate:"max=7"`
	Icon        string `json:"icon" validate:"max=128"`
}

// TagResponse describe una etiqueta.
type TagResponse struct {
	ID          vo.ID  `json:"id"`
	ParentID    *vo.ID `json:"parentId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
	Icon        string `json:"icon"`
	EntityCount int    `json:"entityCount"`
}

// HandleTagsList godoc
//
//	@Summary	Etiquetas
//	@Tags		Tags
//	@Produce	json
//	@Success	200	{array}	TagResponse
//	@Security	Bearer
//	@Router		/v1/tags [get]
func (c *Controller) HandleTagsList(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	ts, err := c.Taxonomy.Tags(r.Context(), a)
	if err != nil {
		return err
	}
	out := make([]TagResponse, len(ts))
	for i, t := range ts {
		out[i] = TagResponse(t)
	}
	web.JSON(w, http.StatusOK, out)
	return nil
}

// HandleTagGet godoc
//
//	@Summary	Obtener una etiqueta
//	@Tags		Tags
//	@Produce	json
//	@Param		id	path		string	true	"ID de la etiqueta"
//	@Success	200	{object}	TagResponse
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/tags/{id} [get]
func (c *Controller) HandleTagGet(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	t, err := c.Taxonomy.Tag(r.Context(), a, id)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, TagResponse(t))
	return nil
}

func (c *Controller) saveTag(w http.ResponseWriter, r *http.Request, id *vo.ID, status int) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req TagRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	t, err := c.Taxonomy.SaveTag(r.Context(), a, dto.TagCmd{
		ID: id, ParentID: req.ParentID, Name: req.Name, Description: req.Description, Color: req.Color, Icon: req.Icon,
	})
	if err != nil {
		return err
	}
	web.JSON(w, status, TagResponse(t))
	return nil
}

// HandleTagCreate godoc
//
//	@Summary	Crear una etiqueta (máx. 5 niveles)
//	@Tags		Tags
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		TagRequest	true	"Etiqueta"
//	@Success	201		{object}	TagResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/tags [post]
func (c *Controller) HandleTagCreate(w http.ResponseWriter, r *http.Request) error {
	return c.saveTag(w, r, nil, http.StatusCreated)
}

// HandleTagUpdate godoc
//
//	@Summary	Editar una etiqueta
//	@Tags		Tags
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string		true	"ID de la etiqueta"
//	@Param		payload	body		TagRequest	true	"Etiqueta"
//	@Success	200		{object}	TagResponse
//	@Failure	400		{object}	web.ErrorBody	"Ciclo o profundidad > 5"
//	@Failure	404		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/tags/{id} [put]
func (c *Controller) HandleTagUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return c.saveTag(w, r, &id, http.StatusOK)
}

// HandleTagDelete godoc
//
//	@Summary	Borrar una etiqueta
//	@Tags		Tags
//	@Param		id	path	string	true	"ID de la etiqueta"
//	@Success	204
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/tags/{id} [delete]
func (c *Controller) HandleTagDelete(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.Taxonomy.DeleteTag(r.Context(), a, id); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// --- Plantillas -------------------------------------------------------------------

// TemplateRequest es el cuerpo de POST/PUT /templates.
type TemplateRequest struct {
	Name                    string         `json:"name" validate:"required,max=255"`
	Description             string         `json:"description" validate:"max=1000"`
	Notes                   string         `json:"notes" validate:"max=10000"`
	DefaultQuantity         *float64       `json:"defaultQuantity" validate:"omitempty,min=0"`
	DefaultInsured          bool           `json:"defaultInsured"`
	DefaultName             string         `json:"defaultName" validate:"max=255"`
	DefaultDescription      string         `json:"defaultDescription" validate:"max=1000"`
	DefaultManufacturer     string         `json:"defaultManufacturer" validate:"max=255"`
	DefaultModelNumber      string         `json:"defaultModelNumber" validate:"max=255"`
	DefaultLifetimeWarranty bool           `json:"defaultLifetimeWarranty"`
	DefaultWarrantyDetails  string         `json:"defaultWarrantyDetails" validate:"max=10000"`
	IncludeWarrantyFields   bool           `json:"includeWarrantyFields"`
	IncludePurchaseFields   bool           `json:"includePurchaseFields"`
	IncludeSoldFields       bool           `json:"includeSoldFields"`
	DefaultTagIDs           []vo.ID        `json:"defaultTagIds" validate:"max=100"`
	DefaultLocationID       *vo.ID         `json:"defaultLocationId"`
	Fields                  []FieldRequest `json:"fields" validate:"max=200,dive"`
}

// TemplateResponse describe una plantilla.
type TemplateResponse struct {
	ID                      vo.ID           `json:"id"`
	Name                    string          `json:"name"`
	Description             string          `json:"description"`
	Notes                   string          `json:"notes"`
	DefaultQuantity         float64         `json:"defaultQuantity"`
	DefaultInsured          bool            `json:"defaultInsured"`
	DefaultName             string          `json:"defaultName"`
	DefaultDescription      string          `json:"defaultDescription"`
	DefaultManufacturer     string          `json:"defaultManufacturer"`
	DefaultModelNumber      string          `json:"defaultModelNumber"`
	DefaultLifetimeWarranty bool            `json:"defaultLifetimeWarranty"`
	DefaultWarrantyDetails  string          `json:"defaultWarrantyDetails"`
	IncludeWarrantyFields   bool            `json:"includeWarrantyFields"`
	IncludePurchaseFields   bool            `json:"includePurchaseFields"`
	IncludeSoldFields       bool            `json:"includeSoldFields"`
	DefaultTagIDs           []vo.ID         `json:"defaultTagIds"`
	DefaultLocationID       *vo.ID          `json:"defaultLocationId"`
	Fields                  []FieldResponse `json:"fields"`
}

// CreateFromTemplateRequest es el cuerpo de POST /templates/{id}/create-item.
type CreateFromTemplateRequest struct {
	Name         string `json:"name" validate:"max=255"`
	EntityTypeID *vo.ID `json:"entityTypeId"`
	ParentID     *vo.ID `json:"parentId"`
}

func templateResponse(t dto.TemplateOut) TemplateResponse {
	fs := make([]FieldResponse, len(t.Fields))
	for i, f := range t.Fields {
		fs[i] = FieldResponse{
			Name: f.Name, Description: f.Description, Type: string(f.Type),
			TextValue: f.TextValue, NumberValue: f.NumberValue, BooleanValue: f.BooleanValue,
		}
		if f.ID != nil {
			fs[i].ID = *f.ID
		}
		if !f.TimeValue.IsZero() {
			tv := f.TimeValue
			fs[i].TimeValue = &tv
		}
	}
	return TemplateResponse{
		ID: t.ID, Name: t.Name, Description: t.Description, Notes: t.Notes, DefaultQuantity: t.DefaultQuantity,
		DefaultInsured: t.DefaultInsured, DefaultName: t.DefaultName, DefaultDescription: t.DefaultDescription,
		DefaultManufacturer: t.DefaultManufacturer, DefaultModelNumber: t.DefaultModelNumber,
		DefaultLifetimeWarranty: t.DefaultLifetimeWarranty, DefaultWarrantyDetails: t.DefaultWarrantyDetails,
		IncludeWarrantyFields: t.IncludeWarrantyFields, IncludePurchaseFields: t.IncludePurchaseFields,
		IncludeSoldFields: t.IncludeSoldFields, DefaultTagIDs: orEmpty(t.DefaultTagIDs),
		DefaultLocationID: t.DefaultLocationID, Fields: fs,
	}
}

// HandleTemplatesList godoc
//
//	@Summary	Plantillas de artículos
//	@Tags		Templates
//	@Produce	json
//	@Success	200	{array}	TemplateResponse
//	@Security	Bearer
//	@Router		/v1/templates [get]
func (c *Controller) HandleTemplatesList(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	ts, err := c.Taxonomy.Templates(r.Context(), a)
	if err != nil {
		return err
	}
	out := make([]TemplateResponse, len(ts))
	for i, t := range ts {
		out[i] = templateResponse(t)
	}
	web.JSON(w, http.StatusOK, out)
	return nil
}

// HandleTemplateGet godoc
//
//	@Summary	Obtener una plantilla
//	@Tags		Templates
//	@Produce	json
//	@Param		id	path		string	true	"ID de la plantilla"
//	@Success	200	{object}	TemplateResponse
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/templates/{id} [get]
func (c *Controller) HandleTemplateGet(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	t, err := c.Taxonomy.Template(r.Context(), a, id)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, templateResponse(t))
	return nil
}

func (c *Controller) saveTemplate(w http.ResponseWriter, r *http.Request, id *vo.ID, status int) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req TemplateRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	qty := 1.0
	if req.DefaultQuantity != nil {
		qty = *req.DefaultQuantity
	}
	t, err := c.Taxonomy.SaveTemplate(r.Context(), a, dto.TemplateCmd{
		ID: id, Name: req.Name, Description: req.Description, Notes: req.Notes, DefaultQuantity: qty,
		DefaultInsured: req.DefaultInsured, DefaultName: req.DefaultName, DefaultDescription: req.DefaultDescription,
		DefaultManufacturer: req.DefaultManufacturer, DefaultModelNumber: req.DefaultModelNumber,
		DefaultLifetimeWarranty: req.DefaultLifetimeWarranty, DefaultWarrantyDetails: req.DefaultWarrantyDetails,
		IncludeWarrantyFields: req.IncludeWarrantyFields, IncludePurchaseFields: req.IncludePurchaseFields,
		IncludeSoldFields: req.IncludeSoldFields, DefaultTagIDs: req.DefaultTagIDs,
		DefaultLocationID: req.DefaultLocationID, Fields: fieldsToDTO(req.Fields),
	})
	if err != nil {
		return err
	}
	web.JSON(w, status, templateResponse(t))
	return nil
}

// HandleTemplateCreate godoc
//
//	@Summary	Crear una plantilla
//	@Tags		Templates
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		TemplateRequest	true	"Plantilla"
//	@Success	201		{object}	TemplateResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/templates [post]
func (c *Controller) HandleTemplateCreate(w http.ResponseWriter, r *http.Request) error {
	return c.saveTemplate(w, r, nil, http.StatusCreated)
}

// HandleTemplateUpdate godoc
//
//	@Summary	Editar una plantilla
//	@Tags		Templates
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string			true	"ID de la plantilla"
//	@Param		payload	body		TemplateRequest	true	"Plantilla"
//	@Success	200		{object}	TemplateResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Failure	404		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/templates/{id} [put]
func (c *Controller) HandleTemplateUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return c.saveTemplate(w, r, &id, http.StatusOK)
}

// HandleTemplateDelete godoc
//
//	@Summary	Borrar una plantilla
//	@Tags		Templates
//	@Param		id	path	string	true	"ID de la plantilla"
//	@Success	204
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/templates/{id} [delete]
func (c *Controller) HandleTemplateDelete(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.Taxonomy.DeleteTemplate(r.Context(), a, id); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// HandleTemplateCreateItem godoc
//
//	@Summary	Crear un artículo desde una plantilla
//	@Tags		Templates
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string						true	"ID de la plantilla"
//	@Param		payload	body		CreateFromTemplateRequest	true	"Nombre, tipo y padre opcionales"
//	@Success	201		{object}	EntityResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Failure	404		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/templates/{id}/create-item [post]
func (c *Controller) HandleTemplateCreateItem(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req CreateFromTemplateRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	cmd := dto.CreateFromTemplateCmd{TemplateID: id, Name: req.Name, ParentID: req.ParentID}
	if req.EntityTypeID != nil {
		cmd.EntityTypeID = *req.EntityTypeID
	}
	e, err := c.Taxonomy.CreateFromTemplate(r.Context(), a, cmd)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusCreated, entityResponse(e))
	return nil
}
