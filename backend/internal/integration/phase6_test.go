package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/usecases"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// --- Dobles ---------------------------------------------------------------------

type printerSpy struct {
	mu      sync.Mutex
	enabled bool
	copies  []int
	fail    error
}

func (p *printerSpy) Enabled() bool { return p.enabled }

func (p *printerSpy) Print(_ context.Context, file []byte, copies int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !bytes.HasPrefix(file, []byte("\x89PNG")) && !bytes.HasPrefix(file, []byte("%PDF-")) {
		return fmt.Errorf("unexpected file")
	}
	p.copies = append(p.copies, copies)
	return p.fail
}

type aiStub struct {
	mu       sync.Mutex
	enabled  bool
	noMatch  bool
	lastText dto.AILookupCmd
	lastPic  dto.PictureLookupCmd
}

func (a *aiStub) Enabled() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.enabled }

func (a *aiStub) LookupByText(_ context.Context, cmd dto.AILookupCmd) (dto.ProductSuggestion, error) {
	a.mu.Lock()
	a.lastText = cmd
	a.mu.Unlock()
	return dto.ProductSuggestion{
		Name: "Bosch GSB 18V", Manufacturer: "Bosch", Tags: []string{"tools"},
		Price:   &dto.AIPrice{Amount: 129.99, Currency: "EUR", Store: "Amazon", URL: "https://shop.example/p"},
		Image:   &dto.AIImage{DataURL: "data:image/png;base64,AAAA", Source: "https://shop.example/p.png"},
		Sources: []string{"https://shop.example/p"},
	}, nil
}

func (a *aiStub) LookupByPicture(_ context.Context, cmd dto.PictureLookupCmd) (dto.PictureSuggestion, error) {
	a.mu.Lock()
	a.lastPic = cmd
	noMatch := a.noMatch
	a.mu.Unlock()
	if noMatch {
		return dto.PictureSuggestion{}, out.ErrNoMatch
	}
	return dto.PictureSuggestion{
		ProductSuggestion: dto.ProductSuggestion{Name: "Drill"},
		Vision:            dto.VisionSummary{BestGuess: "drill", Entities: []string{"Bosch"}},
		Warning:           "partial",
	}, nil
}

type barcodeStub struct {
	err  error
	code string
}

func (b *barcodeStub) Lookup(_ context.Context, code string) ([]dto.BarcodeProduct, error) {
	b.code = code
	if b.err != nil {
		return nil, b.err
	}
	return []dto.BarcodeProduct{{Name: "Galletas", SearchEngine: "openfoodfacts", Barcode: code}}, nil
}

type imageStub struct {
	err  error
	last dto.ImageSearchCmd
}

func (s *imageStub) Search(_ context.Context, cmd dto.ImageSearchCmd) ([]dto.ImageCandidate, error) {
	s.last = cmd
	if s.err != nil {
		return nil, s.err
	}
	return []dto.ImageCandidate{{
		ImageBase64: "data:image/jpeg;base64,AAAA", Title: "Nintendo Switch",
		Source: "https://es.wikipedia.org/wiki/Nintendo_Switch", Provider: "wikipedia",
	}}, nil
}

type iconStub struct{}

func (iconStub) FetchIconify(_ context.Context, prefix, name string) ([]byte, error) {
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><script>alert(2)</script><path d="M0 0h24v24H0z"/></svg>`), nil
}

// --- Helpers ----------------------------------------------------------------------

type labelTemplateResp struct {
	ID       string `json:"id"`
	OwnerID  string `json:"ownerId"`
	Name     string `json:"name"`
	IsShared bool   `json:"isShared"`
}

const labelCanvas = `{"version":"7.0.0","objects":[
	{"type":"barcode","format":"qr","data":"{{asset_url}}","left":2,"top":2,"width":80,"height":80},
	{"type":"textbox","text":"{{name}}","left":90,"top":4,"width":90,"height":40,"fontSize":14,"autoFit":true}
]}`

func labelBody(name string, shared bool) map[string]any {
	return map[string]any{
		"name": name, "width": 50.8, "height": 25.4, "dpi": 150, "outputFormat": "pdf", "isShared": shared,
		"preset": "custom", "canvasData": rawJSON(labelCanvas),
	}
}

type rawJSON string

func (r rawJSON) MarshalJSON() ([]byte, error) { return []byte(r), nil }

// joinCollection invita a bob a la colección de ana y devuelve la cabecera
// para trabajar en ella.
func (h *harness) joinCollection(owner, member session) map[string]string {
	h.t.Helper()
	var inv struct {
		Token string `json:"token"`
	}
	h.call(owner, http.MethodPost, "/api/v1/groups/invitations", map[string]any{
		"uses": 1, "expiresAt": time.Now().Add(time.Hour),
	}, http.StatusCreated, &inv)
	h.call(member, http.MethodPost, "/api/v1/groups/invitations/"+inv.Token, nil, http.StatusOK, nil)
	return map[string]string{"Authorization": "Bearer " + member.token, "X-Tenant": owner.group}
}

func pngDataURL(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// --- Plantillas -----------------------------------------------------------------------

func TestLabelTemplatesOwnershipAndSharing(t *testing.T) {
	h := newHarness(t)
	ana, bob := h.newSession("ana@example.com"), h.newSession("bob@example.com")
	asBob := h.joinCollection(ana, bob)

	var priv labelTemplateResp
	h.call(ana, http.MethodPost, "/api/v1/label-templates", labelBody("Privada", false), http.StatusCreated, &priv)
	path := "/api/v1/label-templates/" + priv.ID

	// Otro miembro no ve ni edita una plantilla privada (404, sin filtrar existencia).
	if r := h.do(req{method: http.MethodGet, path: path, headers: asBob}); r.status != http.StatusNotFound {
		t.Fatalf("private template visible to another member: %d", r.status)
	}
	var list []labelTemplateResp
	r := h.do(req{method: http.MethodGet, path: "/api/v1/label-templates", headers: asBob})
	r.json(t, &list)
	if len(list) != 0 {
		t.Fatalf("bob lists %v", list)
	}

	// Compartida: visible y duplicable, pero solo la edita su propietaria.
	h.call(ana, http.MethodPut, path, labelBody("Compartida", true), http.StatusOK, nil)
	if r := h.do(req{method: http.MethodGet, path: path, headers: asBob}); r.status != http.StatusOK {
		t.Fatalf("shared template: %d", r.status)
	}
	if r := h.do(req{method: http.MethodPut, path: path, body: labelBody("Robada", true), headers: asBob}); r.status != http.StatusForbidden {
		t.Fatalf("non-owner update: %d", r.status)
	}
	if r := h.do(req{method: http.MethodDelete, path: path, headers: asBob}); r.status != http.StatusForbidden {
		t.Fatalf("non-owner delete: %d", r.status)
	}
	var dup labelTemplateResp
	r = h.do(req{method: http.MethodPost, path: path + "/duplicate", headers: asBob})
	r.json(t, &dup)
	if r.status != http.StatusCreated || dup.OwnerID == priv.OwnerID || dup.IsShared || dup.Name != "Compartida (copy)" {
		t.Fatalf("duplicate: %d %+v", r.status, dup)
	}

	// Otra colección: 404.
	carol := h.newSession("carol@example.com")
	h.call(carol, http.MethodGet, path, nil, http.StatusNotFound, nil)

	// Validación: lienzo inválido, preset desconocido, formato y campos extra.
	bad := labelBody("x", false)
	bad["canvasData"] = rawJSON(`{"objects":[{"type":"image","src":"https://evil.example/x.png"}]}`)
	h.call(ana, http.MethodPost, "/api/v1/label-templates", bad, http.StatusBadRequest, nil)
	bad = labelBody("x", false)
	bad["preset"] = "acme-9999"
	h.call(ana, http.MethodPost, "/api/v1/label-templates", bad, http.StatusBadRequest, nil)
	bad = labelBody("x", false)
	bad["ownerId"] = bob.group
	h.call(ana, http.MethodPost, "/api/v1/label-templates", bad, http.StatusBadRequest, nil)

	h.call(ana, http.MethodDelete, path, nil, http.StatusNoContent, nil)
	h.call(ana, http.MethodGet, path, nil, http.StatusNotFound, nil)

	var presets []struct{ Brand string }
	h.call(ana, http.MethodGet, "/api/v1/label-templates/presets", nil, http.StatusOK, &presets)
	var formats []string
	h.call(ana, http.MethodGet, "/api/v1/label-templates/barcode-formats", nil, http.StatusOK, &formats)
	if len(presets) < 5 || len(formats) != 7 {
		t.Fatalf("presets=%d formats=%v", len(presets), formats)
	}
}

// HU-07: render por entidades, ubicaciones y rango de Asset IDs.
func TestLabelRenderingAndLimits(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	item, location := h.types(ana)
	garage := h.createEntity(ana, map[string]any{"name": "Garaje", "entityTypeId": location})
	drill := h.createEntity(ana, map[string]any{"name": "Taladro", "entityTypeId": item, "parentId": garage.ID})
	var tmpl labelTemplateResp
	h.call(ana, http.MethodPost, "/api/v1/label-templates", labelBody("Etiqueta", false), http.StatusCreated, &tmpl)
	base := "/api/v1/label-templates/" + tmpl.ID

	r := h.call(ana, http.MethodGet, base+"/preview?entityId="+drill.ID, nil, http.StatusOK, nil)
	if r.header.Get("Content-Type") != "image/png" || !strings.Contains(r.header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("preview headers: %v", r.header)
	}
	h.call(ana, http.MethodGet, base+"/preview", nil, http.StatusOK, nil)

	r = h.call(ana, http.MethodPost, base+"/render", map[string]any{"entityIds": []string{drill.ID}, "format": "png"}, http.StatusOK, nil)
	if !bytes.HasPrefix(r.body, []byte("\x89PNG")) || !strings.Contains(r.header.Get("Content-Disposition"), "attachment") {
		t.Fatal("render png")
	}
	r = h.call(ana, http.MethodPost, base+"/render-assets", map[string]any{
		"from": "000-001", "to": "000-030", "format": "pdf", "pageSize": "A4", "showCutGuide": true,
	}, http.StatusOK, nil)
	if r.header.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(r.body, []byte("%PDF-")) {
		t.Fatal("render-assets pdf")
	}
	if pages := bytes.Count(r.body, []byte("/Type /Page\n")); pages != 1 {
		t.Errorf("30 labels of 50.8x25.4 mm on A4 must fit one page, got %d", pages)
	}
	h.call(ana, http.MethodPost, base+"/render-locations", map[string]any{"format": "pdf"}, http.StatusOK, nil)
	h.call(ana, http.MethodPost, base+"/render-locations", map[string]any{"entityIds": []string{drill.ID}, "format": "pdf"}, http.StatusBadRequest, nil)

	// Límites (OWASP API4).
	many := make([]string, labeling.MaxRenderItems+1)
	for i := range many {
		many[i] = drill.ID
	}
	h.call(ana, http.MethodPost, base+"/render", map[string]any{"entityIds": many, "format": "pdf"}, http.StatusBadRequest, nil)
	h.call(ana, http.MethodPost, base+"/render-assets", map[string]any{"from": "000-001", "to": "001-002", "format": "pdf"}, http.StatusBadRequest, nil)
	h.call(ana, http.MethodPost, base+"/render", map[string]any{"entityIds": []string{vo.NewID().String()}, "format": "pdf"}, http.StatusBadRequest, nil)

	// BOLA: la entidad o la plantilla de otra colección no se pueden usar.
	bob := h.newSession("bob@example.com")
	h.call(bob, http.MethodPost, base+"/render", map[string]any{"entityIds": []string{drill.ID}, "format": "pdf"}, http.StatusNotFound, nil)
	var bobTmpl labelTemplateResp
	h.call(bob, http.MethodPost, "/api/v1/label-templates", labelBody("Bob", false), http.StatusCreated, &bobTmpl)
	h.call(bob, http.MethodPost, "/api/v1/label-templates/"+bobTmpl.ID+"/render", map[string]any{"entityIds": []string{drill.ID}, "format": "pdf"}, http.StatusBadRequest, nil)
}

// capturingRenderer registra los valores de los placeholders.
type capturingRenderer struct {
	out.LabelRenderer
	data []out.LabelData
}

func (c *capturingRenderer) Validate([]byte) error { return nil }

func (c *capturingRenderer) Render(_ context.Context, _ labeling.LabelTemplate, d []out.LabelData, _ out.RenderOptions) (dto.RenderedLabel, error) {
	c.data = d
	return dto.RenderedLabel{MimeType: "image/png", Data: []byte("\x89PNG")}, nil
}

func TestLabelPlaceholderValues(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	item, location := h.types(ana)
	house := h.createEntity(ana, map[string]any{"name": "Casa", "entityTypeId": location})
	garage := h.createEntity(ana, map[string]any{"name": "Garaje", "entityTypeId": location, "parentId": house.ID})
	var tag struct{ ID string }
	h.call(ana, http.MethodPost, "/api/v1/tags", map[string]any{"name": "Herramientas"}, http.StatusCreated, &tag)
	drill := h.createEntity(ana, map[string]any{
		"name": "Taladro", "entityTypeId": item, "parentId": garage.ID, "quantity": 2, "tagIds": []string{tag.ID},
	})
	h.createEntity(ana, map[string]any{"name": "Broca", "entityTypeId": item, "parentId": drill.ID})

	rec := &capturingRenderer{}
	uc, err := usecases.NewLabelUseCase(h.cdeps, usecases.LabelDeps{Templates: h.repos.LabelTemplates, Renderer: rec}, usecases.LabelOptions{BaseURL: "https://bh.example/"})
	if err != nil {
		t.Fatal(err)
	}
	userID := mustUser(t, h, "ana@example.com")
	gid, _ := vo.ParseID(ana.group)
	actor := dto.Actor{UserID: userID, Tenant: vo.MustTenantID(gid), Role: vo.RoleOwner, TokenRole: vo.AuthRoleUser}
	tmpl, err := uc.Save(context.Background(), actor, dto.LabelTemplateCmd{Name: "t", Width: 50, Height: 25, DPI: 96, OutputFormat: labeling.FormatPNG})
	if err != nil {
		t.Fatal(err)
	}
	drillID, _ := vo.ParseID(drill.ID)
	if _, err := uc.Render(context.Background(), actor, dto.RenderCmd{TemplateID: tmpl.ID, EntityIDs: []vo.ID{drillID}, Format: labeling.FormatPNG}); err != nil {
		t.Fatal(err)
	}
	v := rec.data[0].Values
	want := map[labeling.Placeholder]string{
		"name": "Taladro", "asset_id": drill.AssetID,
		"location": "Garaje", "location_path": "Casa / Garaje", "tags": "Herramientas", "quantity": "2",
		"item_count": "1", "item_url": "https://bh.example/item/" + drill.ID,
		"location_url": "https://bh.example/location/" + garage.ID, "asset_url": "https://bh.example/a/" + drill.AssetID,
	}
	for k, w := range want {
		if v[k] != w {
			t.Errorf("{{%s}} = %q, want %q", k, v[k], w)
		}
	}
	if v["current_date"] == "" || v["current_time"] == "" {
		t.Error("date placeholders missing")
	}
}

func TestLabelPrinting(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	item, _ := h.types(ana)
	a := h.createEntity(ana, map[string]any{"name": "A", "entityTypeId": item})
	b := h.createEntity(ana, map[string]any{"name": "B", "entityTypeId": item})
	var tmpl labelTemplateResp
	h.call(ana, http.MethodPost, "/api/v1/label-templates", labelBody("P", false), http.StatusCreated, &tmpl)
	path := "/api/v1/label-templates/" + tmpl.ID + "/print"

	h.call(ana, http.MethodPost, path, map[string]any{"items": []map[string]any{
		{"entityId": a.ID, "copies": 2}, {"entityId": b.ID, "copies": 1},
	}}, http.StatusNoContent, nil)
	if fmt.Sprint(h.printer.copies) != "[2 1]" {
		t.Fatalf("copies = %v", h.printer.copies)
	}
	h.call(ana, http.MethodPost, path, map[string]any{"items": []map[string]any{{"entityId": a.ID, "copies": 101}}}, http.StatusBadRequest, nil)
	h.call(ana, http.MethodPost, path, map[string]any{"items": []map[string]any{
		{"entityId": a.ID, "copies": 100}, {"entityId": a.ID, "copies": 100}, {"entityId": a.ID, "copies": 100},
		{"entityId": a.ID, "copies": 100}, {"entityId": a.ID, "copies": 100}, {"entityId": a.ID, "copies": 1},
	}}, http.StatusBadRequest, nil)

	h.printer.fail = fmt.Errorf("printer offline")
	h.call(ana, http.MethodPost, path, map[string]any{"items": []map[string]any{{"entityId": a.ID, "copies": 1}}}, http.StatusBadGateway, nil)
	h.printer.enabled = false
	h.call(ana, http.MethodPost, path, map[string]any{"items": []map[string]any{{"entityId": a.ID, "copies": 1}}}, http.StatusServiceUnavailable, nil)
}

func TestQuickLabelAndQRCode(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	lr := h.login("ana@example.com", false)
	item, location := h.types(ana)
	garage := h.createEntity(ana, map[string]any{"name": "Garaje", "entityTypeId": location})
	drill := h.createEntity(ana, map[string]any{"name": "Taladro", "entityTypeId": item, "parentId": garage.ID})

	// Con el token de adjuntos en la query (uso en <img src>).
	r := h.do(req{method: http.MethodGet, path: "/api/v1/labelmaker/item/" + drill.ID + "?access_token=" + lr.AttachmentToken})
	if r.status != http.StatusOK || r.header.Get("Content-Type") != "image/png" {
		t.Fatalf("quick label: %d %s", r.status, r.body)
	}
	img, err := png.Decode(bytes.NewReader(r.body))
	if err != nil || img.Bounds().Dx() != 526 || img.Bounds().Dy() != 200 {
		t.Fatalf("quick label size: %v %v", err, img)
	}
	// Imprimir exige token de usuario.
	r = h.do(req{method: http.MethodGet, path: "/api/v1/labelmaker/item/" + drill.ID + "?print=true&access_token=" + lr.AttachmentToken})
	if r.status != http.StatusForbidden {
		t.Fatalf("print with attachments token: %d", r.status)
	}
	h.call(ana, http.MethodGet, "/api/v1/labelmaker/entity/"+drill.ID+"?print=true", nil, http.StatusOK, nil)
	if len(h.printer.copies) != 1 {
		t.Fatal("quick label not printed")
	}
	h.call(ana, http.MethodGet, "/api/v1/labelmaker/location/"+drill.ID, nil, http.StatusNotFound, nil)
	h.call(ana, http.MethodGet, "/api/v1/labelmaker/location/"+garage.ID, nil, http.StatusOK, nil)
	h.call(ana, http.MethodGet, "/api/v1/labelmaker/asset/"+drill.AssetID, nil, http.StatusOK, nil)
	h.call(ana, http.MethodGet, "/api/v1/labelmaker/asset/999-999", nil, http.StatusOK, nil) // etiquetado previo
	h.call(ana, http.MethodGet, "/api/v1/labelmaker/shelf/"+drill.ID, nil, http.StatusBadRequest, nil)

	r = h.do(req{method: http.MethodGet, path: "/api/v1/qrcode?data=https%3A%2F%2Fbh.example%2Fa%2F000-001&access_token=" + lr.AttachmentToken})
	if r.status != http.StatusOK || r.header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("qrcode: %d", r.status)
	}
	h.call(ana, http.MethodGet, "/api/v1/qrcode?data=", nil, http.StatusBadRequest, nil)
	if r := h.do(req{method: http.MethodGet, path: "/api/v1/qrcode?data=x"}); r.status != http.StatusUnauthorized {
		t.Fatalf("anonymous qrcode: %d", r.status)
	}
}

// --- IA, códigos de barras e iconos ---------------------------------------------------------

// HU-06 y RNF-07.
func TestAILookupEndpoints(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	body := map[string]any{"prompt": "taladro bosch gsb 18v", "existingTags": []string{"tools"}, "language": "es"}

	// Sin clave: 503.
	h.call(ana, http.MethodPost, "/api/v1/products/ai-lookup", body, http.StatusServiceUnavailable, nil)

	h.ai.enabled = true
	var s struct {
		Name          string   `json:"name"`
		PurchasePrice *float64 `json:"purchasePrice"`
		PurchaseFrom  string   `json:"purchaseFrom"`
		ImageBase64   string   `json:"imageBase64"`
		Tags          []string `json:"tags"`
	}
	h.call(ana, http.MethodPost, "/api/v1/products/ai-lookup", body, http.StatusOK, &s)
	if s.Name != "Bosch GSB 18V" || s.PurchasePrice == nil || *s.PurchasePrice != 129.99 || s.PurchaseFrom != "Amazon" || s.ImageBase64 == "" {
		t.Fatalf("suggestion = %+v", s)
	}
	// Nada se ha guardado: la ficha solo se propone.
	var list listResp
	h.call(ana, http.MethodGet, "/api/v1/entities", nil, http.StatusOK, &list)
	for _, e := range list.Items {
		if e.Name == "Bosch GSB 18V" {
			t.Fatal("AI suggestion must not be persisted")
		}
	}
	// Prompt demasiado largo: 400.
	h.call(ana, http.MethodPost, "/api/v1/products/ai-lookup", map[string]any{"prompt": strings.Repeat("a", 2001)}, http.StatusBadRequest, nil)

	// Límite por usuario (3/min en el harness): la 4.ª petición es 429.
	r := h.do(req{method: http.MethodPost, path: "/api/v1/products/ai-lookup", body: body, headers: bearer(ana.token)})
	if r.status != http.StatusTooManyRequests || r.header.Get("Retry-After") == "" {
		t.Fatalf("ai limiter: %d", r.status)
	}
	// Otro usuario no comparte el cupo.
	bob := h.newSession("bob@example.com")
	h.call(bob, http.MethodPost, "/api/v1/products/ai-lookup", body, http.StatusOK, nil)
}

func TestPictureLookupEndpoint(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	h.ai.enabled = true
	img := pngDataURL(t)

	var s struct {
		Name    string `json:"name"`
		Warning string `json:"warning"`
		Vision  struct {
			BestGuess string `json:"bestGuess"`
		} `json:"vision"`
	}
	h.call(ana, http.MethodPost, "/api/v1/products/picture-lookup", map[string]any{"image": img}, http.StatusOK, &s)
	if s.Vision.BestGuess != "drill" || s.Warning != "partial" {
		t.Fatalf("picture = %+v", s)
	}
	if h.ai.lastPic.MimeType != "image/png" {
		t.Errorf("mime must come from content sniffing, got %q", h.ai.lastPic.MimeType)
	}
	// Una "imagen" que es HTML o SVG se rechaza aunque diga ser PNG.
	fake := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("<html><script>alert(1)</script></html>"))
	h.call(ana, http.MethodPost, "/api/v1/products/picture-lookup", map[string]any{"image": fake}, http.StatusBadRequest, nil)
	h.call(ana, http.MethodPost, "/api/v1/products/picture-lookup", map[string]any{"image": "%%%"}, http.StatusBadRequest, nil)

	h.ai.noMatch = true
	bob := h.newSession("bob@example.com") // ana ya agotó su cupo de 3/min
	h.call(bob, http.MethodPost, "/api/v1/products/picture-lookup", map[string]any{"image": img}, http.StatusUnprocessableEntity, nil)
}

func TestBarcodeSearchEndpoint(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	var res []struct {
		Name    string `json:"name"`
		Barcode string `json:"barcode"`
	}
	h.call(ana, http.MethodGet, "/api/v1/products/search-from-barcode?productEAN=5901234123457", nil, http.StatusOK, &res)
	if len(res) != 1 || res[0].Barcode != "5901234123457" {
		t.Fatalf("results = %+v", res)
	}
	h.call(ana, http.MethodGet, "/api/v1/products/search-from-barcode?productEAN=5901234123458", nil, http.StatusBadRequest, nil)
	h.call(ana, http.MethodGet, "/api/v1/products/search-from-barcode?productEAN=../../etc", nil, http.StatusBadRequest, nil)
	h.barcodes.err = out.ErrUpstream
	h.call(ana, http.MethodGet, "/api/v1/products/search-from-barcode?productEAN=5901234123457", nil, http.StatusBadGateway, nil)
}

// La búsqueda de fotos solo propone: devuelve candidatas y no guarda nada.
func TestImageSearchEndpoint(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	var res []struct {
		ImageBase64 string `json:"imageBase64"`
		Provider    string `json:"provider"`
		Source      string `json:"source"`
	}
	body := map[string]any{"query": "  Nintendo   Switch ", "language": "es-ES"}
	h.call(ana, http.MethodPost, "/api/v1/products/image-search", body, http.StatusOK, &res)
	if len(res) != 1 || res[0].Provider != "wikipedia" || res[0].ImageBase64 == "" {
		t.Fatalf("results = %+v", res)
	}
	if h.images.last.Query != "Nintendo Switch" || h.images.last.Language != "es-ES" {
		t.Fatalf("cmd = %+v", h.images.last)
	}
	h.call(ana, http.MethodPost, "/api/v1/products/image-search", map[string]any{"query": "x"}, http.StatusBadRequest, nil)
	h.call(ana, http.MethodPost, "/api/v1/products/image-search", map[string]any{"query": strings.Repeat("a", 201)}, http.StatusBadRequest, nil)
	h.images.err = out.ErrUpstream
	bob := h.newSession("bob@example.com") // ana ya agotó su cupo de 3/min
	h.call(bob, http.MethodPost, "/api/v1/products/image-search", body, http.StatusBadGateway, nil)
	h.call(session{}, http.MethodPost, "/api/v1/products/image-search", body, http.StatusUnauthorized, nil)
}

// RF-27: iconos de Iconify o subidos, saneados y aislados por colección.
func TestLocationIcons(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	lr := h.login("ana@example.com", false)
	var icon struct {
		Icon string `json:"icon"`
	}

	h.call(ana, http.MethodPost, "/api/v1/location-icons", map[string]any{"data": pngDataURL(t)}, http.StatusCreated, &icon)
	if !strings.HasPrefix(icon.Icon, "custom:") || !strings.HasSuffix(icon.Icon, ".png") {
		t.Fatalf("icon = %q", icon.Icon)
	}
	file := strings.TrimPrefix(icon.Icon, "custom:")
	r := h.do(req{method: http.MethodGet, path: "/api/v1/location-icons/" + file + "?access_token=" + lr.AttachmentToken})
	if r.status != http.StatusOK || r.header.Get("Content-Type") != "image/png" ||
		r.header.Get("Cache-Control") != "private, max-age=31536000, immutable" ||
		!strings.Contains(r.header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("get icon: %d %v", r.status, r.header)
	}

	// SVG subido e Iconify: se guardan saneados.
	svg := `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script><a href="javascript:alert(2)"><rect width="5" height="5"/></a></svg>`
	h.call(ana, http.MethodPost, "/api/v1/location-icons", map[string]any{
		"data": "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)),
	}, http.StatusCreated, &icon)
	for _, ic := range []string{icon.Icon, ""} {
		if ic == "" {
			h.call(ana, http.MethodPost, "/api/v1/location-icons", map[string]any{"iconify": "mdi:sofa"}, http.StatusCreated, &icon)
			ic = icon.Icon
		}
		r := h.call(ana, http.MethodGet, "/api/v1/location-icons/"+strings.TrimPrefix(ic, "custom:"), nil, http.StatusOK, nil)
		low := strings.ToLower(string(r.body))
		if r.header.Get("Content-Type") != "image/svg+xml" || strings.Contains(low, "script") || strings.Contains(low, "javascript:") || strings.Contains(low, "onload") {
			t.Fatalf("unsanitised svg %s: %s", ic, r.body)
		}
	}

	// Entradas inválidas.
	html := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("<html><body>x</body></html>"))
	for _, body := range []map[string]any{
		{"data": html}, {"iconify": "mdi:sofa", "data": pngDataURL(t)}, {}, {"iconify": "../../x"},
		{"data": "data:image/png;base64," + strings.Repeat("A", 1500000)},
	} {
		r := h.do(req{method: http.MethodPost, path: "/api/v1/location-icons", body: body, headers: bearer(ana.token)})
		if r.status != http.StatusBadRequest && r.status != http.StatusRequestEntityTooLarge {
			t.Errorf("%v: status %d", body, r.status)
		}
	}
	h.call(ana, http.MethodGet, "/api/v1/location-icons/..%2F..%2Fsecret.png", nil, http.StatusNotFound, nil)
	h.call(ana, http.MethodGet, "/api/v1/location-icons/"+strings.Repeat("a", 64)+".exe", nil, http.StatusNotFound, nil)

	// Otra colección no puede leerlo.
	bob := h.newSession("bob@example.com")
	h.call(bob, http.MethodGet, "/api/v1/location-icons/"+file, nil, http.StatusNotFound, nil)
}
