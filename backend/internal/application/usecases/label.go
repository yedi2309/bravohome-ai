package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	"github.com/yedi2309/bravohome-ai/backend/internal/shared"
)

// ErrPrintFailed indica que el comando de impresión falló (HTTP 502).
var ErrPrintFailed = errors.New("label could not be printed")

// LabelDeps son los puertos de etiquetas. Printer puede ser nil o estar
// deshabilitado: imprimir responde entonces 503.
type LabelDeps struct {
	Templates out.LabelTemplateRepository
	Renderer  out.LabelRenderer
	Printer   out.LabelPrinter
}

// QuickLabelOptions reflejan BRAVOHOME_LABEL_MAKER_* (píxeles).
type QuickLabelOptions struct {
	Width, Height, Padding, Margin int
	FontSize                       float64
	AdditionalInformation          string
}

// LabelOptions configuran el caso de uso.
type LabelOptions struct {
	// BaseURL es BRAVOHOME_OPTIONS_HOSTNAME, para {{item_url}} y los QR.
	BaseURL string
	Quick   QuickLabelOptions
}

// LabelUseCase implementa in.LabelUseCase (UC12, UC13).
type LabelUseCase struct {
	d    *CollectionDeps
	l    LabelDeps
	opts LabelOptions
}

var _ in.LabelUseCase = (*LabelUseCase)(nil)

// NewLabelUseCase crea el caso de uso.
func NewLabelUseCase(d *CollectionDeps, l LabelDeps, opts LabelOptions) (*LabelUseCase, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	if l.Templates == nil || l.Renderer == nil {
		return nil, errIncomplete
	}
	q := &opts.Quick
	if q.Width <= 0 {
		q.Width = 526
	}
	if q.Height <= 0 {
		q.Height = 200
	}
	if q.Padding < 0 {
		q.Padding = 0
	}
	if q.FontSize <= 0 {
		q.FontSize = 32
	}
	opts.BaseURL = strings.TrimRight(opts.BaseURL, "/")
	return &LabelUseCase{d: d, l: l, opts: opts}, nil
}

// Presets devuelve el catálogo de formatos comerciales.
func (uc *LabelUseCase) Presets() []labeling.Preset { return labeling.Presets }

// BarcodeFormats devuelve los formatos de código admitidos.
func (uc *LabelUseCase) BarcodeFormats() []labeling.BarcodeFormat { return labeling.BarcodeFormats }

// --- Plantillas ----------------------------------------------------------------

func labelOut(t labeling.LabelTemplate) dto.LabelTemplateOut {
	id := t.ID
	return dto.LabelTemplateOut{
		ID: t.ID, OwnerID: t.OwnerID,
		LabelTemplateCmd: dto.LabelTemplateCmd{
			ID: &id, Name: t.Name, Description: t.Description, Width: t.Width, Height: t.Height,
			Preset: t.Preset, IsShared: t.IsShared, CanvasData: t.CanvasData, OutputFormat: t.OutputFormat,
			DPI: t.DPI, SheetLayout: t.SheetLayout, OffsetX: t.OffsetX, OffsetY: t.OffsetY,
		},
	}
}

// visible carga una plantilla que el actor puede ver. Las privadas de otro
// miembro responden 404, como las de otra colección (no se filtra su
// existencia).
func (uc *LabelUseCase) visible(ctx context.Context, actor dto.Actor, id vo.ID) (labeling.LabelTemplate, error) {
	t, err := uc.l.Templates.FindByID(ctx, actor.Tenant, id)
	if err != nil {
		return labeling.LabelTemplate{}, err
	}
	if !t.VisibleTo(actor.UserID) {
		return labeling.LabelTemplate{}, domain.ErrNotFound
	}
	return t, nil
}

// List devuelve las plantillas propias y las compartidas de la colección.
func (uc *LabelUseCase) List(ctx context.Context, actor dto.Actor) ([]dto.LabelTemplateOut, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	ts, err := uc.l.Templates.ListVisible(ctx, actor.Tenant, actor.UserID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.LabelTemplateOut, len(ts))
	for i, t := range ts {
		out[i] = labelOut(t)
	}
	return out, nil
}

// Get devuelve una plantilla visible.
func (uc *LabelUseCase) Get(ctx context.Context, actor dto.Actor, id vo.ID) (dto.LabelTemplateOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.LabelTemplateOut{}, err
	}
	t, err := uc.visible(ctx, actor, id)
	if err != nil {
		return dto.LabelTemplateOut{}, err
	}
	return labelOut(t), nil
}

// Save crea (ID nil) o actualiza una plantilla. Solo su propietario puede
// modificarla; las compartidas son de solo lectura para el resto.
func (uc *LabelUseCase) Save(ctx context.Context, actor dto.Actor, cmd dto.LabelTemplateCmd) (dto.LabelTemplateOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.LabelTemplateOut{}, err
	}
	t := labeling.LabelTemplate{
		GroupID: actor.Tenant, OwnerID: actor.UserID, Name: strings.TrimSpace(cmd.Name), Description: cmd.Description,
		Width: cmd.Width, Height: cmd.Height, Preset: strings.TrimSpace(cmd.Preset), IsShared: cmd.IsShared,
		CanvasData: cmd.CanvasData, OutputFormat: cmd.OutputFormat, DPI: cmd.DPI, SheetLayout: cmd.SheetLayout,
		OffsetX: cmd.OffsetX, OffsetY: cmd.OffsetY,
	}
	if t.Preset != "" && t.Preset != "custom" {
		if _, ok := labeling.FindPreset(t.Preset); !ok {
			return dto.LabelTemplateOut{}, domain.NewValidation("preset", "is not a known preset")
		}
	}
	if err := t.Validate(); err != nil {
		return dto.LabelTemplateOut{}, err
	}
	if err := uc.l.Renderer.Validate(t.CanvasData); err != nil {
		return dto.LabelTemplateOut{}, err
	}
	if cmd.ID == nil {
		t.ID = vo.NewID()
		saved, err := uc.l.Templates.Create(ctx, actor.Tenant, t)
		if err != nil {
			return dto.LabelTemplateOut{}, err
		}
		return labelOut(saved), nil
	}
	cur, err := uc.visible(ctx, actor, *cmd.ID)
	if err != nil {
		return dto.LabelTemplateOut{}, err
	}
	if !cur.EditableBy(actor.UserID) {
		return dto.LabelTemplateOut{}, domain.ErrForbidden
	}
	t.ID, t.OwnerID = cur.ID, cur.OwnerID
	saved, err := uc.l.Templates.Update(ctx, actor.Tenant, t)
	if err != nil {
		return dto.LabelTemplateOut{}, err
	}
	return labelOut(saved), nil
}

// Delete borra una plantilla propia.
func (uc *LabelUseCase) Delete(ctx context.Context, actor dto.Actor, id vo.ID) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	t, err := uc.visible(ctx, actor, id)
	if err != nil {
		return err
	}
	if !t.EditableBy(actor.UserID) {
		return domain.ErrForbidden
	}
	return uc.l.Templates.Delete(ctx, actor.Tenant, id)
}

// Duplicate copia una plantilla visible como plantilla privada del actor.
func (uc *LabelUseCase) Duplicate(ctx context.Context, actor dto.Actor, id vo.ID) (dto.LabelTemplateOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.LabelTemplateOut{}, err
	}
	t, err := uc.visible(ctx, actor, id)
	if err != nil {
		return dto.LabelTemplateOut{}, err
	}
	t.ID, t.OwnerID, t.IsShared = vo.NewID(), actor.UserID, false
	name := []rune(t.Name + " (copy)")
	if len(name) > labeling.MaxNameLength {
		name = name[:labeling.MaxNameLength]
	}
	t.Name = string(name)
	saved, err := uc.l.Templates.Create(ctx, actor.Tenant, t)
	if err != nil {
		return dto.LabelTemplateOut{}, err
	}
	return labelOut(saved), nil
}

// --- Valores de los placeholders ---------------------------------------------------

// entityURL es la página de la entidad en la SPA.
func (uc *LabelUseCase) entityURL(id vo.ID, isLocation bool) string {
	if isLocation {
		return uc.opts.BaseURL + "/location/" + id.String()
	}
	return uc.opts.BaseURL + "/item/" + id.String()
}

func (uc *LabelUseCase) assetURL(a vo.AssetID) string {
	if a.IsZero() {
		return ""
	}
	return uc.opts.BaseURL + "/a/" + a.String()
}

// baseValues son los placeholders que no dependen de una entidad.
func (uc *LabelUseCase) baseValues(asset vo.AssetID) map[labeling.Placeholder]string {
	now := uc.d.Clock.Now()
	v := map[labeling.Placeholder]string{
		"current_date": now.Format("2006-01-02"),
		"current_time": now.Format("15:04"),
	}
	if !asset.IsZero() {
		v["asset_id"], v["asset_url"] = asset.String(), uc.assetURL(asset)
	}
	return v
}

// labelValues calcula los 17 placeholders de cada entidad: ubicación
// efectiva (override o ubicación ancestro más cercana), su ruta, etiquetas,
// número de hijos y URLs.
func (uc *LabelUseCase) labelValues(ctx context.Context, tenant vo.TenantID, es []entity.Entity) ([]out.LabelData, error) {
	types, err := uc.d.typeMap(ctx, tenant)
	if err != nil {
		return nil, err
	}
	tags, err := uc.d.Tags.List(ctx, tenant)
	if err != nil {
		return nil, err
	}
	tagNames := make(map[vo.ID]string, len(tags))
	for _, t := range tags {
		tagNames[t.ID] = t.Name
	}
	ids := make([]vo.ID, len(es))
	for i, e := range es {
		ids[i] = e.ID
	}
	entityTags, err := uc.d.Entities.TagIDsByEntity(ctx, tenant, ids)
	if err != nil {
		return nil, err
	}

	type info struct {
		location *vo.ID
		path     []vo.ID // raíz → ubicación
		children int
	}
	infos := make([]info, len(es))
	var nameIDs []vo.ID
	isLoc := map[vo.ID]bool{}
	for i, e := range es {
		anc, err := uc.d.Entities.Ancestors(ctx, tenant, e.ID)
		if err != nil {
			return nil, err
		}
		nodes, err := uc.d.Entities.Nodes(ctx, tenant, anc)
		if err != nil {
			return nil, err
		}
		for _, n := range nodes {
			isLoc[n.ID] = n.IsLocation
		}
		var loc *vo.ID
		var chain []vo.ID // más cercano primero
		if e.LocationID != nil {
			loc = e.LocationID
			above, err := uc.d.Entities.Ancestors(ctx, tenant, *loc)
			if err != nil {
				return nil, err
			}
			chain = append([]vo.ID{*loc}, above...)
		} else {
			for j, a := range anc {
				if isLoc[a] {
					loc, chain = &anc[j], anc[j:]
					break
				}
			}
		}
		path := make([]vo.ID, 0, len(chain))
		for j := len(chain) - 1; j >= 0; j-- {
			path = append(path, chain[j])
		}
		children, err := uc.d.Entities.Children(ctx, tenant, e.ID)
		if err != nil {
			return nil, err
		}
		infos[i] = info{location: loc, path: path, children: len(children)}
		nameIDs = append(nameIDs, path...)
	}
	names, err := uc.d.entityNames(ctx, tenant, nameIDs)
	if err != nil {
		return nil, err
	}

	data := make([]out.LabelData, len(es))
	for i, e := range es {
		v := uc.baseValues(e.AssetID)
		v["name"], v["description"], v["notes"] = e.Name, e.Description, e.Notes
		v["serial_number"], v["model_number"], v["manufacturer"] = e.SerialNumber, e.ModelNumber, e.Manufacturer
		v["quantity"] = strconv.FormatFloat(e.Quantity, 'f', -1, 64)
		v["item_count"] = strconv.Itoa(infos[i].children)
		v["item_url"] = uc.entityURL(e.ID, types[e.TypeID].IsLocation)
		if loc := infos[i].location; loc != nil {
			v["location"], v["location_url"] = names[*loc], uc.entityURL(*loc, true)
			parts := make([]string, 0, len(infos[i].path))
			for _, p := range infos[i].path {
				parts = append(parts, names[p])
			}
			v["location_path"] = strings.Join(parts, " / ")
		} else {
			v["location"], v["location_path"], v["location_url"] = "", "", ""
		}
		var tn []string
		for _, t := range entityTags[e.ID] {
			if n, ok := tagNames[t]; ok {
				tn = append(tn, n)
			}
		}
		v["tags"] = strings.Join(tn, ", ")
		if e.AssetID.IsZero() {
			v["asset_id"], v["asset_url"] = "", ""
		}
		data[i] = out.LabelData{Values: v}
	}
	return data, nil
}

// sampleValues rellena la vista previa cuando no se elige una entidad real.
func (uc *LabelUseCase) sampleValues() map[labeling.Placeholder]string {
	v := uc.baseValues(1)
	sample := map[labeling.Placeholder]string{
		"name": "Sample item", "description": "Item used to preview the label", "serial_number": "SN-0001",
		"model_number": "MD-01", "manufacturer": "BravoHome", "location": "Garage",
		"location_path": "Home / Garage", "tags": "tools, sample", "quantity": "1", "item_count": "0",
		"notes": "Preview", "item_url": uc.opts.BaseURL + "/item/sample", "location_url": uc.opts.BaseURL + "/location/sample",
	}
	for k, s := range sample {
		v[k] = s
	}
	return v
}

// --- Render --------------------------------------------------------------------

// loadEntities carga las entidades en el orden pedido. Con onlyLocations
// todas deben ser ubicaciones.
func (uc *LabelUseCase) loadEntities(ctx context.Context, tenant vo.TenantID, ids []vo.ID, onlyLocations bool) ([]entity.Entity, error) {
	var types map[vo.ID]entity.EntityType
	if onlyLocations {
		var err error
		if types, err = uc.d.typeMap(ctx, tenant); err != nil {
			return nil, err
		}
	}
	es := make([]entity.Entity, 0, len(ids))
	for _, id := range ids {
		e, err := uc.d.Entities.FindByID(ctx, tenant, id)
		if isNotFound(err) {
			return nil, domain.NewValidation("entityIds", "references a record that does not exist in this collection")
		}
		if err != nil {
			return nil, err
		}
		if onlyLocations && !types[e.TypeID].IsLocation {
			return nil, domain.NewValidation("entityIds", "must reference locations")
		}
		es = append(es, e)
	}
	return es, nil
}

// allLocations devuelve hasta 500 ubicaciones de la colección.
func (uc *LabelUseCase) allLocations(ctx context.Context, tenant vo.TenantID) ([]entity.Entity, error) {
	yes := true
	q := dto.EntityQuery{Page: shared.NewPage(1, labeling.MaxRenderItems), IsLocation: &yes, OrderBy: dto.OrderByName}
	page, _, err := uc.d.Entities.List(ctx, tenant, q, nil)
	if err != nil {
		return nil, err
	}
	if len(page.Items) == 0 {
		return nil, domain.NewValidation("entityIds", "there are no locations to print")
	}
	return page.Items, nil
}

func renderOpts(f labeling.OutputFormat, p labeling.PageSize, cut bool, skip int) out.RenderOptions {
	return out.RenderOptions{Format: f, PageSize: p, ShowCutGuide: cut, SkipLabels: skip}
}

// Preview dibuja la plantilla en PNG con una entidad real o datos de
// ejemplo.
func (uc *LabelUseCase) Preview(ctx context.Context, actor dto.Actor, id vo.ID, sample *vo.ID) (dto.RenderedLabel, error) {
	if err := memberOf(actor); err != nil {
		return dto.RenderedLabel{}, err
	}
	t, err := uc.visible(ctx, actor, id)
	if err != nil {
		return dto.RenderedLabel{}, err
	}
	data := []out.LabelData{{Values: uc.sampleValues()}}
	if sample != nil {
		es, err := uc.loadEntities(ctx, actor.Tenant, []vo.ID{*sample}, false)
		if err != nil {
			return dto.RenderedLabel{}, err
		}
		if data, err = uc.labelValues(ctx, actor.Tenant, es); err != nil {
			return dto.RenderedLabel{}, err
		}
	}
	return uc.l.Renderer.Render(ctx, t, data, renderOpts(labeling.FormatPNG, "", false, 0))
}

// Render genera las etiquetas de entidades concretas (o de todas las
// ubicaciones con OnlyLocations y sin IDs).
func (uc *LabelUseCase) Render(ctx context.Context, actor dto.Actor, cmd dto.RenderCmd) (dto.RenderedLabel, error) {
	if err := memberOf(actor); err != nil {
		return dto.RenderedLabel{}, err
	}
	if err := cmd.Validate(); err != nil {
		return dto.RenderedLabel{}, err
	}
	t, err := uc.visible(ctx, actor, cmd.TemplateID)
	if err != nil {
		return dto.RenderedLabel{}, err
	}
	var es []entity.Entity
	if cmd.OnlyLocations && len(cmd.EntityIDs) == 0 {
		es, err = uc.allLocations(ctx, actor.Tenant)
	} else {
		es, err = uc.loadEntities(ctx, actor.Tenant, cmd.EntityIDs, cmd.OnlyLocations)
	}
	if err != nil {
		return dto.RenderedLabel{}, err
	}
	data, err := uc.labelValues(ctx, actor.Tenant, es)
	if err != nil {
		return dto.RenderedLabel{}, err
	}
	return uc.l.Renderer.Render(ctx, t, data, renderOpts(cmd.Format, cmd.PageSize, cmd.ShowCutGuide, cmd.SkipLabels))
}

// RenderAssets genera una etiqueta por Asset ID del rango. Los Asset IDs
// sin entidad se imprimen con los datos del Asset ID (etiquetado previo).
func (uc *LabelUseCase) RenderAssets(ctx context.Context, actor dto.Actor, cmd dto.RenderAssetsCmd) (dto.RenderedLabel, error) {
	if err := memberOf(actor); err != nil {
		return dto.RenderedLabel{}, err
	}
	if err := cmd.Validate(); err != nil {
		return dto.RenderedLabel{}, err
	}
	t, err := uc.visible(ctx, actor, cmd.TemplateID)
	if err != nil {
		return dto.RenderedLabel{}, err
	}
	data := make([]out.LabelData, 0, cmd.To-cmd.From+1)
	for a := cmd.From; a <= cmd.To; a++ {
		found, err := uc.d.Entities.FindByAssetID(ctx, actor.Tenant, a)
		if err != nil && !isNotFound(err) {
			return dto.RenderedLabel{}, err
		}
		if len(found) == 0 {
			data = append(data, out.LabelData{Values: uc.baseValues(a)})
			continue
		}
		vals, err := uc.labelValues(ctx, actor.Tenant, found[:1])
		if err != nil {
			return dto.RenderedLabel{}, err
		}
		data = append(data, vals[0])
	}
	return uc.l.Renderer.Render(ctx, t, data, renderOpts(cmd.Format, cmd.PageSize, cmd.ShowCutGuide, cmd.SkipLabels))
}

func (uc *LabelUseCase) printerReady() error {
	if uc.l.Printer == nil || !uc.l.Printer.Enabled() {
		return ErrFeatureUnavailable
	}
	return nil
}

// Print imprime cada entidad con sus copias usando el comando configurado.
func (uc *LabelUseCase) Print(ctx context.Context, actor dto.Actor, cmd dto.PrintCmd) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	if err := uc.printerReady(); err != nil {
		return err
	}
	if err := cmd.Validate(); err != nil {
		return err
	}
	t, err := uc.visible(ctx, actor, cmd.TemplateID)
	if err != nil {
		return err
	}
	es, err := uc.loadEntities(ctx, actor.Tenant, cmd.EntityIDs, cmd.OnlyLocations)
	if err != nil {
		return err
	}
	data, err := uc.labelValues(ctx, actor.Tenant, es)
	if err != nil {
		return err
	}
	for i, d := range data {
		label, err := uc.l.Renderer.Render(ctx, t, []out.LabelData{d}, renderOpts(t.OutputFormat, "", false, 0))
		if err != nil {
			return err
		}
		if err := uc.l.Printer.Print(ctx, label.Data, cmd.Copies[i]); err != nil {
			return fmt.Errorf("%w: %w", ErrPrintFailed, err)
		}
	}
	return nil
}

// --- Etiqueta rápida y QR ------------------------------------------------------------

// quickTemplate construye la etiqueta por defecto a partir de la
// configuración (píxeles a 96 DPI): QR a la izquierda; nombre, Asset ID,
// ubicación e información adicional a la derecha.
func (uc *LabelUseCase) quickTemplate(qrData string) (labeling.LabelTemplate, error) {
	q := uc.opts.Quick
	w, h, pad := float64(q.Width), float64(q.Height), float64(q.Padding)
	side := h - 2*pad
	textX := pad + side + float64(q.Margin)
	textW := w - textX - pad
	if side < 8 || textW < 8 {
		return labeling.LabelTemplate{}, domain.NewValidation("labelMaker", "label size is too small for its padding")
	}
	info := "{{asset_id}}\n{{location_path}}"
	if extra := strings.TrimSpace(q.AdditionalInformation); extra != "" {
		info += "\n" + extra
	}
	nameH := q.FontSize * 2.4
	objects := []map[string]any{
		{"type": "barcode", "format": "qr", "data": qrData, "left": pad, "top": pad, "width": side, "height": side},
		{"type": "textbox", "text": "{{name}}", "left": textX, "top": pad, "width": textW, "height": nameH,
			"fontSize": q.FontSize, "fontWeight": "bold", "autoFit": true, "fill": "#000000"},
		{"type": "textbox", "text": info, "left": textX, "top": pad + nameH, "width": textW,
			"height": max(h-2*pad-nameH, 1), "fontSize": q.FontSize * 0.6, "autoFit": true, "fill": "#000000"},
	}
	canvas, err := json.Marshal(map[string]any{"version": "7.0.0", "background": "#ffffff", "objects": objects})
	if err != nil {
		return labeling.LabelTemplate{}, err
	}
	const pxToMM = 25.4 / 96
	return labeling.LabelTemplate{
		Name: "quick", Width: w * pxToMM, Height: h * pxToMM, DPI: 96,
		OutputFormat: labeling.FormatPNG, CanvasData: canvas,
	}, nil
}

// QuickLabel genera (y opcionalmente imprime) la etiqueta por defecto de una
// entidad o de un Asset ID. Sin imprimir admite tokens de rol attachments
// (para <img src>); imprimir exige un token de rol user.
func (uc *LabelUseCase) QuickLabel(ctx context.Context, actor dto.Actor, cmd dto.QuickLabelCmd) (dto.RenderedLabel, error) {
	if err := actor.Validate(); err != nil {
		return dto.RenderedLabel{}, err
	}
	if err := cmd.Validate(); err != nil {
		return dto.RenderedLabel{}, err
	}
	if cmd.Print {
		if err := actor.RequireUserToken(); err != nil {
			return dto.RenderedLabel{}, err
		}
		if err := uc.printerReady(); err != nil {
			return dto.RenderedLabel{}, err
		}
	}
	var data out.LabelData
	var e *entity.Entity
	if cmd.Kind == dto.QuickAsset {
		found, err := uc.d.Entities.FindByAssetID(ctx, actor.Tenant, cmd.Asset)
		if err != nil && !isNotFound(err) {
			return dto.RenderedLabel{}, err
		}
		if len(found) > 0 {
			e = &found[0]
		} else {
			data = out.LabelData{Values: uc.baseValues(cmd.Asset)}
		}
	} else {
		found, err := uc.d.Entities.FindByID(ctx, actor.Tenant, cmd.ID)
		if err != nil {
			return dto.RenderedLabel{}, err
		}
		if cmd.Kind != dto.QuickEntity {
			t, err := uc.d.EntityTypes.FindByID(ctx, actor.Tenant, found.TypeID)
			if err != nil {
				return dto.RenderedLabel{}, err
			}
			if t.IsLocation != (cmd.Kind == dto.QuickLocation) {
				return dto.RenderedLabel{}, domain.ErrNotFound
			}
		}
		e = &found
	}
	if e != nil {
		vals, err := uc.labelValues(ctx, actor.Tenant, []entity.Entity{*e})
		if err != nil {
			return dto.RenderedLabel{}, err
		}
		data = vals[0]
	}
	qr := "{{item_url}}"
	if data.Values["asset_url"] != "" {
		qr = "{{asset_url}}"
	}
	t, err := uc.quickTemplate(qr)
	if err != nil {
		return dto.RenderedLabel{}, err
	}
	label, err := uc.l.Renderer.Render(ctx, t, []out.LabelData{data}, renderOpts(labeling.FormatPNG, "", false, 0))
	if err != nil {
		return dto.RenderedLabel{}, err
	}
	if cmd.Print {
		if err := uc.l.Printer.Print(ctx, label.Data, 1); err != nil {
			return dto.RenderedLabel{}, fmt.Errorf("%w: %w", ErrPrintFailed, err)
		}
	}
	return label, nil
}

// QRCode genera un QR con logo (admite tokens de rol attachments).
func (uc *LabelUseCase) QRCode(_ context.Context, actor dto.Actor, data string) (dto.RenderedLabel, error) {
	if err := actor.Validate(); err != nil {
		return dto.RenderedLabel{}, err
	}
	return uc.l.Renderer.QRCode(data)
}
