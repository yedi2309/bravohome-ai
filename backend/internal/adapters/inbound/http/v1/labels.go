package v1

import (
	"bytes"
	"encoding/json"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// SheetLayoutBody es la maquetación de hoja (mm).
type SheetLayoutBody struct {
	PageSize     string  `json:"pageSize" validate:"required,oneof=Letter A4 Custom"`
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

// LabelTemplateRequest es el cuerpo de POST/PUT /label-templates.
// canvasData es el JSON de Fabric.js (objeto, hasta 4 MiB).
type LabelTemplateRequest struct {
	Name         string           `json:"name" validate:"required,max=255"`
	Description  string           `json:"description" validate:"max=1000"`
	Width        float64          `json:"width"`
	Height       float64          `json:"height"`
	Preset       string           `json:"preset" validate:"max=64"`
	IsShared     bool             `json:"isShared"`
	CanvasData   json.RawMessage  `json:"canvasData" swaggertype:"object"`
	OutputFormat string           `json:"outputFormat" validate:"required,oneof=png pdf"`
	DPI          int              `json:"dpi"`
	SheetLayout  *SheetLayoutBody `json:"sheetLayout"`
	OffsetX      float64          `json:"offsetX"`
	OffsetY      float64          `json:"offsetY"`
}

// LabelTemplateResponse describe una plantilla.
type LabelTemplateResponse struct {
	ID           vo.ID            `json:"id"`
	OwnerID      vo.ID            `json:"ownerId"`
	Name         string           `json:"name"`
	Description  string           `json:"description"`
	Width        float64          `json:"width"`
	Height       float64          `json:"height"`
	Preset       string           `json:"preset"`
	IsShared     bool             `json:"isShared"`
	CanvasData   json.RawMessage  `json:"canvasData" swaggertype:"object"`
	OutputFormat string           `json:"outputFormat"`
	DPI          int              `json:"dpi"`
	SheetLayout  *SheetLayoutBody `json:"sheetLayout"`
	OffsetX      float64          `json:"offsetX"`
	OffsetY      float64          `json:"offsetY"`
}

// LabelPresetResponse es un formato comercial.
type LabelPresetResponse struct {
	ID     string           `json:"id"`
	Brand  string           `json:"brand"`
	Name   string           `json:"name"`
	Width  float64          `json:"width"`
	Height float64          `json:"height"`
	Sheet  *SheetLayoutBody `json:"sheet"`
}

// RenderRequest es el cuerpo de POST .../render y .../render-locations.
type RenderRequest struct {
	EntityIDs    []vo.ID `json:"entityIds"`
	Format       string  `json:"format" validate:"required,oneof=png pdf"`
	PageSize     string  `json:"pageSize" validate:"omitempty,oneof=Letter A4 Custom"`
	ShowCutGuide bool    `json:"showCutGuide"`
	SkipLabels   int     `json:"skipLabels"`
}

// RenderAssetsRequest es el cuerpo de POST .../render-assets.
type RenderAssetsRequest struct {
	From         vo.AssetID `json:"from" swaggertype:"string" example:"000-001"`
	To           vo.AssetID `json:"to" swaggertype:"string" example:"000-030"`
	Format       string     `json:"format" validate:"required,oneof=png pdf"`
	PageSize     string     `json:"pageSize" validate:"omitempty,oneof=Letter A4 Custom"`
	ShowCutGuide bool       `json:"showCutGuide"`
	SkipLabels   int        `json:"skipLabels"`
}

// PrintItem es una entidad y sus copias.
type PrintItem struct {
	EntityID vo.ID `json:"entityId"`
	Copies   int   `json:"copies"`
}

// PrintRequest es el cuerpo de POST .../print y .../print-locations.
type PrintRequest struct {
	Items []PrintItem `json:"items" validate:"required,min=1,max=500"`
}

func sheetIn(s *SheetLayoutBody) *labeling.SheetLayout {
	if s == nil {
		return nil
	}
	return &labeling.SheetLayout{
		PageSize: labeling.PageSize(s.PageSize), PageWidth: s.PageWidth, PageHeight: s.PageHeight,
		Columns: s.Columns, Rows: s.Rows, MarginTop: s.MarginTop, MarginLeft: s.MarginLeft,
		GutterX: s.GutterX, GutterY: s.GutterY, ShowCutGuide: s.ShowCutGuide,
	}
}

func sheetOut(s *labeling.SheetLayout) *SheetLayoutBody {
	if s == nil {
		return nil
	}
	return &SheetLayoutBody{
		PageSize: string(s.PageSize), PageWidth: s.PageWidth, PageHeight: s.PageHeight,
		Columns: s.Columns, Rows: s.Rows, MarginTop: s.MarginTop, MarginLeft: s.MarginLeft,
		GutterX: s.GutterX, GutterY: s.GutterY, ShowCutGuide: s.ShowCutGuide,
	}
}

func labelTemplateResponse(t dto.LabelTemplateOut) LabelTemplateResponse {
	canvas := json.RawMessage(t.CanvasData)
	if len(canvas) == 0 {
		canvas = json.RawMessage("null")
	}
	return LabelTemplateResponse{
		ID: t.ID, OwnerID: t.OwnerID, Name: t.Name, Description: t.Description, Width: t.Width, Height: t.Height,
		Preset: t.Preset, IsShared: t.IsShared, CanvasData: canvas, OutputFormat: string(t.OutputFormat),
		DPI: t.DPI, SheetLayout: sheetOut(t.SheetLayout), OffsetX: t.OffsetX, OffsetY: t.OffsetY,
	}
}

// canvasIn exige un objeto JSON o null.
func canvasIn(raw json.RawMessage) ([]byte, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if raw[0] != '{' {
		return nil, domain.NewValidation("canvasData", "must be a JSON object")
	}
	return raw, nil
}

// writeLabel envía un render binario. Los PDF y PNG generados por el
// servidor se sirven con CSP sandbox y sin caché compartida.
func writeLabel(w http.ResponseWriter, l dto.RenderedLabel, name string, inline bool, cache string) {
	h := w.Header()
	h.Set("Content-Type", l.MimeType)
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", cache)
	disposition := "attachment"
	if inline {
		disposition = "inline"
	}
	ext := ".png"
	switch l.MimeType {
	case "application/pdf":
		ext = ".pdf"
	case "image/jpeg":
		ext = ".jpg"
	}
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name + ext}))
	h.Set("Content-Length", strconv.Itoa(len(l.Data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(l.Data)
}

// HandleLabelTemplatesList godoc
//
//	@Summary	Listar plantillas de etiquetas propias y compartidas
//	@Tags		Labels
//	@Produce	json
//	@Success	200	{array}	LabelTemplateResponse
//	@Security	Bearer
//	@Router		/v1/label-templates [get]
func (c *Controller) HandleLabelTemplatesList(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	ts, err := c.Labels.List(r.Context(), a)
	if err != nil {
		return err
	}
	res := make([]LabelTemplateResponse, len(ts))
	for i, t := range ts {
		res[i] = labelTemplateResponse(t)
	}
	web.JSON(w, http.StatusOK, res)
	return nil
}

func (c *Controller) saveLabelTemplate(w http.ResponseWriter, r *http.Request, id *vo.ID, status int) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req LabelTemplateRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	canvas, err := canvasIn(req.CanvasData)
	if err != nil {
		return err
	}
	t, err := c.Labels.Save(r.Context(), a, dto.LabelTemplateCmd{
		ID: id, Name: req.Name, Description: req.Description, Width: req.Width, Height: req.Height,
		Preset: req.Preset, IsShared: req.IsShared, CanvasData: canvas, OutputFormat: labeling.OutputFormat(req.OutputFormat),
		DPI: req.DPI, SheetLayout: sheetIn(req.SheetLayout), OffsetX: req.OffsetX, OffsetY: req.OffsetY,
	})
	if err != nil {
		return err
	}
	web.JSON(w, status, labelTemplateResponse(t))
	return nil
}

// HandleLabelTemplateCreate godoc
//
//	@Summary	Crear una plantilla de etiqueta
//	@Tags		Labels
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		LabelTemplateRequest	true	"Plantilla"
//	@Success	201		{object}	LabelTemplateResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/label-templates [post]
func (c *Controller) HandleLabelTemplateCreate(w http.ResponseWriter, r *http.Request) error {
	return c.saveLabelTemplate(w, r, nil, http.StatusCreated)
}

// HandleLabelTemplateUpdate godoc
//
//	@Summary	Editar una plantilla de etiqueta propia
//	@Tags		Labels
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string					true	"ID"
//	@Param		payload	body		LabelTemplateRequest	true	"Plantilla"
//	@Success	200		{object}	LabelTemplateResponse
//	@Failure	403		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/label-templates/{id} [put]
func (c *Controller) HandleLabelTemplateUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return c.saveLabelTemplate(w, r, &id, http.StatusOK)
}

// HandleLabelTemplateGet godoc
//
//	@Summary	Obtener una plantilla de etiqueta
//	@Tags		Labels
//	@Produce	json
//	@Param		id	path		string	true	"ID"
//	@Success	200	{object}	LabelTemplateResponse
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/label-templates/{id} [get]
func (c *Controller) HandleLabelTemplateGet(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	t, err := c.Labels.Get(r.Context(), a, id)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, labelTemplateResponse(t))
	return nil
}

// HandleLabelTemplateDelete godoc
//
//	@Summary	Borrar una plantilla de etiqueta propia
//	@Tags		Labels
//	@Param		id	path	string	true	"ID"
//	@Success	204
//	@Failure	403	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/label-templates/{id} [delete]
func (c *Controller) HandleLabelTemplateDelete(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.Labels.Delete(r.Context(), a, id); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// HandleLabelTemplateDuplicate godoc
//
//	@Summary	Duplicar una plantilla como plantilla privada
//	@Tags		Labels
//	@Produce	json
//	@Param		id	path		string	true	"ID"
//	@Success	201	{object}	LabelTemplateResponse
//	@Security	Bearer
//	@Router		/v1/label-templates/{id}/duplicate [post]
func (c *Controller) HandleLabelTemplateDuplicate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	t, err := c.Labels.Duplicate(r.Context(), a, id)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusCreated, labelTemplateResponse(t))
	return nil
}

// HandleLabelPresets godoc
//
//	@Summary	Formatos comerciales (Avery, Brother, Dymo, Brady, Zebra)
//	@Tags		Labels
//	@Produce	json
//	@Success	200	{array}	LabelPresetResponse
//	@Security	Bearer
//	@Router		/v1/label-templates/presets [get]
func (c *Controller) HandleLabelPresets(w http.ResponseWriter, _ *http.Request) error {
	ps := c.Labels.Presets()
	res := make([]LabelPresetResponse, len(ps))
	for i, p := range ps {
		res[i] = LabelPresetResponse{ID: p.ID, Brand: p.Brand, Name: p.Name, Width: p.Width, Height: p.Height, Sheet: sheetOut(p.Sheet)}
	}
	web.JSON(w, http.StatusOK, res)
	return nil
}

// HandleBarcodeFormats godoc
//
//	@Summary	Formatos de código admitidos
//	@Tags		Labels
//	@Produce	json
//	@Success	200	{array}	string
//	@Security	Bearer
//	@Router		/v1/label-templates/barcode-formats [get]
func (c *Controller) HandleBarcodeFormats(w http.ResponseWriter, _ *http.Request) error {
	web.JSON(w, http.StatusOK, c.Labels.BarcodeFormats())
	return nil
}

// HandleLabelPreview godoc
//
//	@Summary		Vista previa PNG de una plantilla
//	@Description	Con entityId usa los datos de esa entidad; sin él, datos de ejemplo.
//	@Tags			Labels
//	@Produce		png
//	@Param			id			path	string	true	"ID"
//	@Param			entityId	query	string	false	"Entidad de ejemplo"
//	@Success		200
//	@Security		Bearer
//	@Router			/v1/label-templates/{id}/preview [get]
func (c *Controller) HandleLabelPreview(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var sample *vo.ID
	if s := r.URL.Query().Get("entityId"); s != "" {
		eid, err := vo.ParseID(s)
		if err != nil {
			return domain.NewValidation("entityId", "must be a UUID")
		}
		sample = &eid
	}
	l, err := c.Labels.Preview(r.Context(), a, id, sample)
	if err != nil {
		return err
	}
	writeLabel(w, l, "preview", true, "no-store")
	return nil
}

func (c *Controller) render(w http.ResponseWriter, r *http.Request, onlyLocations bool) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req RenderRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	extendDeadlines(w, 5*time.Minute)
	l, err := c.Labels.Render(r.Context(), a, dto.RenderCmd{
		TemplateID: id, EntityIDs: req.EntityIDs, OnlyLocations: onlyLocations,
		Format: labeling.OutputFormat(req.Format), PageSize: labeling.PageSize(req.PageSize),
		ShowCutGuide: req.ShowCutGuide, SkipLabels: req.SkipLabels,
	})
	if err != nil {
		return err
	}
	writeLabel(w, l, "labels", false, "no-store")
	return nil
}

// HandleLabelRender godoc
//
//	@Summary	Generar etiquetas (PNG o PDF) para hasta 500 entidades
//	@Tags		Labels
//	@Accept		json
//	@Produce	application/pdf,png
//	@Param		id		path	string			true	"ID de la plantilla"
//	@Param		payload	body	RenderRequest	true	"Entidades y maquetación"
//	@Success	200
//	@Failure	400	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/label-templates/{id}/render [post]
func (c *Controller) HandleLabelRender(w http.ResponseWriter, r *http.Request) error {
	return c.render(w, r, false)
}

// HandleLabelRenderLocations godoc
//
//	@Summary		Generar etiquetas de ubicaciones
//	@Description	Sin entityIds genera las de todas las ubicaciones (hasta 500).
//	@Tags			Labels
//	@Accept			json
//	@Produce		application/pdf,png
//	@Param			id		path	string			true	"ID de la plantilla"
//	@Param			payload	body	RenderRequest	true	"Ubicaciones y maquetación"
//	@Success		200
//	@Security		Bearer
//	@Router			/v1/label-templates/{id}/render-locations [post]
func (c *Controller) HandleLabelRenderLocations(w http.ResponseWriter, r *http.Request) error {
	return c.render(w, r, true)
}

// HandleLabelRenderAssets godoc
//
//	@Summary	Generar etiquetas para un rango de Asset IDs (hasta 1000)
//	@Tags		Labels
//	@Accept		json
//	@Produce	application/pdf,png
//	@Param		id		path	string				true	"ID de la plantilla"
//	@Param		payload	body	RenderAssetsRequest	true	"Rango y maquetación"
//	@Success	200
//	@Security	Bearer
//	@Router		/v1/label-templates/{id}/render-assets [post]
func (c *Controller) HandleLabelRenderAssets(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req RenderAssetsRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	extendDeadlines(w, 5*time.Minute)
	l, err := c.Labels.RenderAssets(r.Context(), a, dto.RenderAssetsCmd{
		TemplateID: id, From: req.From, To: req.To, Format: labeling.OutputFormat(req.Format),
		PageSize: labeling.PageSize(req.PageSize), ShowCutGuide: req.ShowCutGuide, SkipLabels: req.SkipLabels,
	})
	if err != nil {
		return err
	}
	writeLabel(w, l, "asset-labels", false, "no-store")
	return nil
}

func (c *Controller) print(w http.ResponseWriter, r *http.Request, onlyLocations bool) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req PrintRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	cmd := dto.PrintCmd{TemplateID: id, OnlyLocations: onlyLocations}
	for _, it := range req.Items {
		cmd.EntityIDs = append(cmd.EntityIDs, it.EntityID)
		cmd.Copies = append(cmd.Copies, it.Copies)
	}
	extendDeadlines(w, 10*time.Minute)
	if err := c.Labels.Print(r.Context(), a, cmd); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// HandleLabelPrint godoc
//
//	@Summary		Imprimir etiquetas con el comando del servidor
//	@Description	Ejecuta BRAVOHOME_LABEL_MAKER_PRINT_COMMAND sin shell (60 s por ejecución). 1–100 copias por entidad y 500 en total. 503 si no hay comando.
//	@Tags			Labels
//	@Accept			json
//	@Param			id		path	string			true	"ID de la plantilla"
//	@Param			payload	body	PrintRequest	true	"Entidades y copias"
//	@Success		204
//	@Failure		503	{object}	web.ErrorBody
//	@Security		Bearer
//	@Router			/v1/label-templates/{id}/print [post]
func (c *Controller) HandleLabelPrint(w http.ResponseWriter, r *http.Request) error {
	return c.print(w, r, false)
}

// HandleLabelPrintLocations godoc
//
//	@Summary	Imprimir etiquetas de ubicaciones
//	@Tags		Labels
//	@Accept		json
//	@Param		id		path	string			true	"ID de la plantilla"
//	@Param		payload	body	PrintRequest	true	"Ubicaciones y copias"
//	@Success	204
//	@Security	Bearer
//	@Router		/v1/label-templates/{id}/print-locations [post]
func (c *Controller) HandleLabelPrintLocations(w http.ResponseWriter, r *http.Request) error {
	return c.print(w, r, true)
}

// HandleQuickLabel godoc
//
//	@Summary		Etiqueta rápida de una entidad o Asset ID
//	@Description	PNG con QR, nombre, Asset ID y ubicación. Admite el token de adjuntos salvo con print=true.
//	@Tags			Labels
//	@Produce		png
//	@Param			kind	path	string	true	"entity, item, location o asset"
//	@Param			id		path	string	true	"UUID o Asset ID (000-001)"
//	@Param			print	query	bool	false	"Enviar a la impresora"
//	@Success		200
//	@Security		Bearer
//	@Router			/v1/labelmaker/{kind}/{id} [get]
func (c *Controller) HandleQuickLabel(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	cmd := dto.QuickLabelCmd{Kind: dto.QuickLabelKind(chi.URLParam(r, "kind"))}
	var v domain.Validator
	cmd.Print = queryBool(r.URL.Query(), "print", &v)
	if err := v.Err(); err != nil {
		return err
	}
	raw := chi.URLParam(r, "id")
	if cmd.Kind == dto.QuickAsset {
		if cmd.Asset, err = vo.ParseAssetID(raw); err != nil {
			return domain.NewValidation("id", "must be an asset ID")
		}
	} else if cmd.ID, err = pathID(r, "id"); err != nil {
		return err
	}
	l, err := c.Labels.QuickLabel(r.Context(), a, cmd)
	if err != nil {
		return err
	}
	writeLabel(w, l, "label", true, "private, no-cache")
	return nil
}

// HandleQRCode godoc
//
//	@Summary		QR con el logo de BravoHome
//	@Description	JPEG; data hasta 2048 bytes. Admite el token de adjuntos.
//	@Tags			Labels
//	@Produce		jpeg
//	@Param			data	query	string	true	"Contenido del QR"
//	@Success		200
//	@Failure		400	{object}	web.ErrorBody
//	@Security		Bearer
//	@Router			/v1/qrcode [get]
func (c *Controller) HandleQRCode(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	l, err := c.Labels.QRCode(r.Context(), a, r.URL.Query().Get("data"))
	if err != nil {
		return err
	}
	writeLabel(w, l, "qrcode", true, "private, max-age=3600")
	return nil
}
