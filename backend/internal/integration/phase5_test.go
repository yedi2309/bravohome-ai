package integration

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/usecases"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// multipartBody construye un formulario con un fichero y campos.
func multipartBody(t *testing.T, field, filename, contentType string, data []byte, fields map[string]string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	h := make(map[string][]string)
	h["Content-Disposition"] = []string{`form-data; name="` + field + `"; filename="` + filename + `"`}
	h["Content-Type"] = []string{contentType}
	part, err := w.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = w.Close()
	return buf.Bytes(), w.FormDataContentType()
}

func (h *harness) upload(s session, path, field, filename, ctype string, data []byte, fields map[string]string, extra map[string]string) resp {
	h.t.Helper()
	body, ct := multipartBody(h.t, field, filename, ctype, data, fields)
	headers := map[string]string{"Authorization": "Bearer " + s.token, "Content-Type": ct}
	for k, v := range extra {
		headers[k] = v
	}
	return h.do(req{method: http.MethodPost, path: path, raw: body, headers: headers})
}

func pngBytes(t *testing.T, w, hgt int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, hgt))
	for y := range hgt {
		for x := range w {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

type attachmentResp struct {
	ID          string  `json:"id"`
	Type        string  `json:"type"`
	Primary     bool    `json:"primary"`
	Title       string  `json:"title"`
	MimeType    string  `json:"mimeType"`
	ThumbnailID *string `json:"thumbnailId"`
}

type entityWithAttachments struct {
	Attachments []attachmentResp `json:"attachments"`
}

// eventually repite fn hasta que devuelve true o vence el plazo.
func eventually(t *testing.T, what string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !fn() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %s", what)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestAttachmentsUploadThumbnailAndSafeServing(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	item, _ := h.types(s)
	lamp := h.createEntity(s, map[string]any{"name": "Lámpara", "entityTypeId": item})
	base := "/api/v1/entities/" + lamp.ID + "/attachments"

	// Foto PNG: se guarda por hash, queda como principal y genera miniatura.
	img := pngBytes(t, 200, 100)
	r := h.upload(s, base, "file", "lamp.png", "image/png", img, map[string]string{"type": "photo"}, nil)
	if r.status != http.StatusCreated {
		t.Fatalf("upload: %d %s", r.status, r.body)
	}
	var photo attachmentResp
	r.json(t, &photo)
	if !photo.Primary || photo.MimeType != "image/png" || photo.Title != "lamp.png" {
		t.Fatalf("photo: %+v", photo)
	}
	var thumbID string
	eventually(t, "thumbnail", func() bool {
		var e entityWithAttachments
		h.call(s, http.MethodGet, "/api/v1/entities/"+lamp.ID, nil, http.StatusOK, &e)
		for _, a := range e.Attachments {
			if a.ID == photo.ID && a.ThumbnailID != nil {
				thumbID = *a.ThumbnailID
				return true
			}
		}
		return false
	})
	// El listado lleva la foto principal y su miniatura (vista de rejilla).
	var list struct {
		Items []struct {
			ID          string  `json:"id"`
			ImageID     *string `json:"imageId"`
			ThumbnailID *string `json:"thumbnailId"`
		} `json:"items"`
	}
	h.call(s, http.MethodGet, "/api/v1/entities?isLocation=false", nil, http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].ImageID == nil || *list.Items[0].ImageID != photo.ID ||
		list.Items[0].ThumbnailID == nil || *list.Items[0].ThumbnailID != thumbID {
		t.Fatalf("list summary without photo: %+v", list.Items)
	}

	th := h.call(s, http.MethodGet, base+"/"+thumbID, nil, http.StatusOK, nil)
	cfg, _, err := image.DecodeConfig(bytes.NewReader(th.body))
	if err != nil || cfg.Width != 64 || cfg.Height != 32 {
		t.Fatalf("thumbnail %dx%d %v", cfg.Width, cfg.Height, err)
	}

	// La imagen se sirve inline con CSP sandbox; también con el token de
	// rol attachments en ?access_token (assetMW).
	got := h.call(s, http.MethodGet, base+"/"+photo.ID, nil, http.StatusOK, nil)
	if !bytes.Equal(got.body, img) || got.header.Get("Content-Type") != "image/png" ||
		!strings.HasPrefix(got.header.Get("Content-Disposition"), "inline") ||
		!strings.Contains(got.header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("inline image headers: %v", got.header)
	}
	lr := h.login("ana@example.com", false)
	if r := h.do(req{method: http.MethodGet, path: base + "/" + photo.ID + "?access_token=" + lr.AttachmentToken}); r.status != http.StatusOK {
		t.Fatalf("attachment token: %d", r.status)
	}
	if r := h.do(req{method: http.MethodGet, path: "/api/v1/entities/" + lamp.ID + "?access_token=" + lr.AttachmentToken}); r.status != http.StatusUnauthorized && r.status != http.StatusForbidden {
		t.Fatalf("attachment token must not read entities: %d", r.status)
	}

	// HTML disfrazado de imagen y SVG: nunca inline.
	for _, c := range []struct{ name, ctype, data string }{
		{"evil.png", "image/png", "<html><script>alert(document.cookie)</script></html>"},
		{"logo.svg", "image/svg+xml", `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`},
	} {
		r := h.upload(s, base, "file", c.name, c.ctype, []byte(c.data), nil, nil)
		if r.status != http.StatusCreated {
			t.Fatalf("%s: %d %s", c.name, r.status, r.body)
		}
		var a attachmentResp
		r.json(t, &a)
		if a.MimeType == "image/png" || a.MimeType == "image/svg+xml" {
			t.Fatalf("%s stored with client mime %s", c.name, a.MimeType)
		}
		g := h.call(s, http.MethodGet, base+"/"+a.ID, nil, http.StatusOK, nil)
		if g.header.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(g.header.Get("Content-Disposition"), "attachment") {
			t.Fatalf("%s served unsafely: %v", c.name, g.header)
		}
	}

	// Subida demasiado grande: 413.
	if r := h.upload(s, base, "file", "big.bin", "application/octet-stream", make([]byte, 3<<20), nil, nil); r.status != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload: %d", r.status)
	}

	// Otra colección no puede leer el adjunto (BOLA).
	bob := h.newSession("bob@example.com")
	h.call(bob, http.MethodGet, base+"/"+photo.ID, nil, http.StatusNotFound, nil)
	h.call(bob, http.MethodDelete, base+"/"+photo.ID, nil, http.StatusNotFound, nil)

	// Editar y borrar: el blob se elimina cuando nadie lo referencia.
	var upd attachmentResp
	h.call(s, http.MethodPut, base+"/"+photo.ID, map[string]any{"title": "Frontal", "type": "photo", "primary": true}, http.StatusOK, &upd)
	if upd.Title != "Frontal" {
		t.Fatal("update title")
	}
	paths, _ := h.repos.Attachments.Paths(context.Background(), mustTenant(t, s.group))
	h.call(s, http.MethodDelete, base+"/"+photo.ID, nil, http.StatusNoContent, nil)
	for _, p := range paths {
		if n, _ := h.repos.Attachments.CountByPath(context.Background(), p); n == 0 {
			if ok, _ := h.blobs.Exists(context.Background(), p); ok {
				t.Fatalf("orphan blob %s not deleted", p)
			}
		}
	}
}

func TestExternalLinkAttachments(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	item, _ := h.types(s)
	e := h.createEntity(s, map[string]any{"name": "Router", "entityTypeId": item})
	base := "/api/v1/entities/" + e.ID + "/attachments"
	for _, u := range []string{"javascript:alert(1)", "file:///etc/passwd", "https://user:pass@example.com/x"} {
		h.call(s, http.MethodPost, base+"/external", map[string]any{"url": u}, http.StatusBadRequest, nil)
	}
	var a attachmentResp
	h.call(s, http.MethodPost, base+"/external", map[string]any{"url": "https://example.com/manual.pdf", "title": "Manual"}, http.StatusCreated, &a)
	r := h.call(s, http.MethodGet, base+"/"+a.ID, nil, http.StatusFound, nil)
	if r.header.Get("Location") != "https://example.com/manual.pdf" {
		t.Fatalf("redirect to %q", r.header.Get("Location"))
	}
}

const importCSV = "BH.import_ref,BH.parent_import_ref,BH.location,BH.tags,BH.name,BH.quantity,BH.purchase_price,BH.field.Color\n" +
	"drill,,Garaje/Estante A,Herramientas/Eléctricas;Importante,Taladro,1,89.90,rojo\n" +
	"battery,drill,Garaje/Estante A,,Batería,2,20,\n" +
	"cable,,Oficina,,\"=HYPERLINK(\"\"http://evil\"\")\",1,0,\n"

func TestCSVImportExportRoundTrip(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	var res struct{ Created, Updated int }
	r := h.upload(s, "/api/v1/entities/import", "csv", "inv.csv", "text/csv", []byte(importCSV), nil, nil)
	if r.status != http.StatusOK {
		t.Fatalf("import: %d %s", r.status, r.body)
	}
	r.json(t, &res)
	if res.Created != 3 || res.Updated != 0 {
		t.Fatalf("result %+v", res)
	}
	var list listResp
	h.call(s, http.MethodGet, "/api/v1/entities?q=Batería", nil, http.StatusOK, &list)
	if len(list.Items) != 1 {
		t.Fatalf("battery: %+v", list)
	}
	battery := list.Items[0]
	var drills listResp // variable nueva: decodificar sobre list reutilizaría sus punteros
	h.call(s, http.MethodGet, "/api/v1/entities?q=Taladro", nil, http.StatusOK, &drills)
	drill := drills.Items[0]
	if battery.ParentID == nil || *battery.ParentID != drill.ID || battery.LocationID == nil {
		t.Fatalf("parent_import_ref second pass and location override: %+v", battery)
	}

	// Exportación: fórmulas neutralizadas y reimportación idempotente.
	exp := h.call(s, http.MethodGet, "/api/v1/entities/export", nil, http.StatusOK, nil)
	if !strings.Contains(exp.header.Get("Content-Type"), "text/csv") || !strings.Contains(string(exp.body), `'=HYPERLINK`) {
		t.Fatalf("export:\n%s", exp.body)
	}
	if !strings.Contains(string(exp.body), "Garaje/Estante A") || !strings.Contains(string(exp.body), "Herramientas/Eléctricas") {
		t.Fatal("hierarchical paths exported")
	}
	r = h.upload(s, "/api/v1/entities/import", "csv", "again.csv", "text/csv", exp.body, nil, nil)
	r.json(t, &res)
	if r.status != http.StatusOK || res.Created != 0 || res.Updated < 3 {
		t.Fatalf("reimport must only update: %d %+v %s", r.status, res, r.body)
	}
	h.call(s, http.MethodGet, "/api/v1/entities?q=Taladro", nil, http.StatusOK, &list)
	if list.Items[0].AssetID != drill.AssetID || list.Total != 1 {
		t.Fatal("asset id unchanged and no duplicates")
	}

	// Un error en cualquier fila revierte toda la importación.
	bad := "BH.name,BH.quantity\nNuevo,1\nRoto,abc\n"
	r = h.upload(s, "/api/v1/entities/import", "csv", "bad.csv", "text/csv", []byte(bad), nil, nil)
	if r.status != http.StatusBadRequest || !strings.Contains(string(r.body), "line 3") {
		t.Fatalf("bad csv: %d %s", r.status, r.body)
	}
	h.call(s, http.MethodGet, "/api/v1/entities?q=Nuevo", nil, http.StatusOK, &list)
	if list.Total != 0 {
		t.Fatal("import must be atomic")
	}

	bom := h.call(s, http.MethodGet, "/api/v1/reporting/bill-of-materials", nil, http.StatusOK, nil)
	if !strings.Contains(string(bom.body), "TOTAL") || !strings.Contains(string(bom.body), "129.9") {
		t.Fatalf("bill of materials:\n%s", bom.body)
	}
}

type jobResp struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Status   string `json:"status"`
	Progress int    `json:"progress"`
	Error    string `json:"error"`
}

func (h *harness) waitJob(s session, id string, headers map[string]string) jobResp {
	h.t.Helper()
	var j jobResp
	eventually(h.t, "job "+id, func() bool {
		hd := map[string]string{"Authorization": "Bearer " + s.token}
		for k, v := range headers {
			hd[k] = v
		}
		r := h.do(req{method: http.MethodGet, path: "/api/v1/group/exports/" + id, headers: hd})
		r.json(h.t, &j)
		return j.Status == "completed" || j.Status == "failed"
	})
	return j
}

func TestBackupExportAndRestore(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	r := h.upload(ana, "/api/v1/entities/import", "csv", "inv.csv", "text/csv", []byte(importCSV), nil, nil)
	if r.status != http.StatusOK {
		t.Fatal(r.status)
	}
	var list listResp
	h.call(ana, http.MethodGet, "/api/v1/entities?q=Taladro", nil, http.StatusOK, &list)
	img := pngBytes(t, 30, 30)
	if r := h.upload(ana, "/api/v1/entities/"+list.Items[0].ID+"/attachments", "file", "t.png", "image/png", img, map[string]string{"type": "photo"}, nil); r.status != http.StatusCreated {
		t.Fatal(r.status)
	}

	var job jobResp
	h.call(ana, http.MethodPost, "/api/v1/group/exports", nil, http.StatusAccepted, &job)
	if job.Status != "pending" || job.Kind != "export" {
		t.Fatalf("job %+v", job)
	}
	job = h.waitJob(ana, job.ID, nil)
	if job.Status != "completed" || job.Progress != 100 {
		t.Fatalf("export: %+v", job)
	}
	zipResp := h.call(ana, http.MethodGet, "/api/v1/group/exports/"+job.ID+"/download", nil, http.StatusOK, nil)
	zr, err := zip.NewReader(bytes.NewReader(zipResp.body), int64(len(zipResp.body)))
	if err != nil || zr.File[0].Name != "manifest.json" {
		t.Fatalf("zip: %v", err)
	}
	if h.audit.count(out.AuditExportCreated, out.OutcomeSuccess) != 1 || h.audit.count(out.AuditExportDownloaded, out.OutcomeSuccess) != 1 {
		t.Fatal("export events audited")
	}

	// Bob restaura el backup en su colección (recién creada, sin artículos).
	bob := h.newSession("bob@example.com")
	r = h.upload(bob, "/api/v1/group/import", "file", "backup.zip", "application/zip", zipResp.body, nil, nil)
	if r.status != http.StatusAccepted {
		t.Fatalf("import: %d %s", r.status, r.body)
	}
	r.json(t, &job)
	job = h.waitJob(bob, job.ID, nil)
	if job.Status != "completed" {
		t.Fatalf("restore: %+v", job)
	}
	if h.audit.count(out.AuditImportStarted, out.OutcomeSuccess) != 1 {
		t.Fatal("expected import.started audit event")
	}
	var bobList listResp
	h.call(bob, http.MethodGet, "/api/v1/entities?q=Taladro", nil, http.StatusOK, &bobList)
	if len(bobList.Items) != 1 || bobList.Items[0].ID == list.Items[0].ID || bobList.Items[0].AssetID != list.Items[0].AssetID {
		t.Fatalf("restored with new ids and same asset ids: %+v", bobList.Items)
	}
	var e entityWithAttachments
	h.call(bob, http.MethodGet, "/api/v1/entities/"+bobList.Items[0].ID, nil, http.StatusOK, &e)
	var photoID string
	for _, a := range e.Attachments {
		if a.Type == "photo" {
			photoID = a.ID
		}
	}
	got := h.call(bob, http.MethodGet, "/api/v1/entities/"+bobList.Items[0].ID+"/attachments/"+photoID, nil, http.StatusOK, nil)
	if !bytes.Equal(got.body, img) {
		t.Fatal("restored blob content")
	}
	// Las ubicaciones de Bob son exactamente las de Ana: su bootstrap se sustituye.
	var anaLocs, bobLocs listResp
	h.call(ana, http.MethodGet, "/api/v1/entities?isLocation=true&pageSize=100", nil, http.StatusOK, &anaLocs)
	h.call(bob, http.MethodGet, "/api/v1/entities?isLocation=true&pageSize=100", nil, http.StatusOK, &bobLocs)
	if bobLocs.Total != anaLocs.Total || anaLocs.Total != 11 {
		t.Fatalf("locations after restore: bob %d ana %d", bobLocs.Total, anaLocs.Total)
	}

	// Ya tiene artículos: 409.
	r = h.upload(bob, "/api/v1/group/import", "file", "backup.zip", "application/zip", zipResp.body, nil, nil)
	if r.status != http.StatusConflict {
		t.Fatalf("second import: %d", r.status)
	}
	// Ana borra el trabajo y su ZIP.
	h.call(ana, http.MethodDelete, "/api/v1/group/exports/"+job.ID, nil, http.StatusNotFound, nil) // es de Bob
	var jobs []jobResp
	h.call(ana, http.MethodGet, "/api/v1/group/exports", nil, http.StatusOK, &jobs)
	h.call(ana, http.MethodDelete, "/api/v1/group/exports/"+jobs[0].ID, nil, http.StatusNoContent, nil)
	h.call(ana, http.MethodGet, "/api/v1/group/exports/"+jobs[0].ID+"/download", nil, http.StatusNotFound, nil)
}

func TestBackupImportRejectsMaliciousZipAndNonOwners(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("../../etc/cron.d/evil")
	_, _ = io.WriteString(f, "* * * * * root rm -rf /")
	_ = zw.Close()
	r := h.upload(ana, "/api/v1/group/import", "file", "evil.zip", "application/zip", buf.Bytes(), nil, nil)
	if r.status != http.StatusAccepted {
		t.Fatalf("import accepted for async validation: %d %s", r.status, r.body)
	}
	var job jobResp
	r.json(t, &job)
	job = h.waitJob(ana, job.ID, nil)
	if job.Status != "failed" || !strings.Contains(job.Error, "invalid backup") {
		t.Fatalf("zip slip must fail the job: %+v", job)
	}
	if h.audit.count(out.AuditImportFailed, out.OutcomeFailure) != 1 {
		t.Fatal("import.failed audited")
	}

	// Un miembro no propietario no puede restaurar (403).
	var inv struct{ Token string }
	h.call(ana, http.MethodPost, "/api/v1/groups/invitations", map[string]any{"uses": 1, "expiresAt": time.Now().Add(time.Hour)}, http.StatusCreated, &inv)
	bob := h.newSession("bob@example.com")
	h.call(bob, http.MethodPost, "/api/v1/groups/invitations/"+inv.Token, nil, http.StatusOK, nil)
	r = h.upload(bob, "/api/v1/group/import", "file", "b.zip", "application/zip", buf.Bytes(), nil, map[string]string{"X-Tenant": ana.group})
	if r.status != http.StatusForbidden {
		t.Fatalf("member import: %d", r.status)
	}
}

func TestWipeInventory(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	h.upload(ana, "/api/v1/entities/import", "csv", "inv.csv", "text/csv", []byte(importCSV), nil, nil)
	var inv struct{ Token string }
	h.call(ana, http.MethodPost, "/api/v1/groups/invitations", map[string]any{"uses": 1, "expiresAt": time.Now().Add(time.Hour)}, http.StatusCreated, &inv)
	bob := h.newSession("bob@example.com")
	h.call(bob, http.MethodPost, "/api/v1/groups/invitations/"+inv.Token, nil, http.StatusOK, nil)

	// Miembro: bloqueado por ownerMW.
	r := h.do(req{method: http.MethodPost, path: "/api/v1/actions/wipe-inventory", body: map[string]any{"wipeTags": true},
		headers: map[string]string{"Authorization": "Bearer " + bob.token, "X-Tenant": ana.group}})
	if r.status != http.StatusForbidden {
		t.Fatalf("member wipe: %d", r.status)
	}
	var res struct{ Completed int }
	h.call(ana, http.MethodPost, "/api/v1/actions/wipe-inventory", map[string]any{"wipeTags": true, "wipeLocations": true}, http.StatusOK, &res)
	if res.Completed < 3 {
		t.Fatalf("wiped %d", res.Completed)
	}
	var list listResp
	h.call(ana, http.MethodGet, "/api/v1/entities?includeArchived=true", nil, http.StatusOK, &list)
	if list.Total != 0 {
		t.Fatalf("entities left: %d", list.Total)
	}
	if h.audit.count(out.AuditInventoryWiped, out.OutcomeSuccess) != 1 {
		t.Fatal("inventory.wiped audited")
	}

	demo := newHarness(t, func(o *options) { o.demo = true })
	d := demo.newSession("demo-owner@example.com")
	demo.call(d, http.MethodPost, "/api/v1/actions/wipe-inventory", nil, http.StatusForbidden, nil)
	if demo.audit.count(out.AuditInventoryWiped, out.OutcomeDenied) != 1 {
		t.Fatal("denied wipe audited")
	}
}

func TestMaintenanceActions(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	item, _ := h.types(s)
	e := h.createEntity(s, map[string]any{"name": "Cafetera", "entityTypeId": item})
	var res struct{ Completed int }
	h.call(s, http.MethodPost, "/api/v1/actions/ensure-import-refs", nil, http.StatusOK, &res)
	if res.Completed < 1 {
		t.Fatalf("import refs: %d", res.Completed)
	}
	h.call(s, http.MethodPost, "/api/v1/actions/ensure-import-refs", nil, http.StatusOK, &res)
	if res.Completed != 0 {
		t.Fatal("idempotent")
	}
	for _, a := range []string{"ensure-asset-ids", "zero-item-time-fields", "set-primary-photos", "create-missing-thumbnails"} {
		h.call(s, http.MethodPost, "/api/v1/actions/"+a, nil, http.StatusOK, nil)
	}
	_ = e
}

func TestNotifiersAndSSRF(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	var n struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	h.call(s, http.MethodPost, "/api/v1/notifiers", map[string]any{"name": "ntfy", "url": "ntfy://user:secret@ntfy.sh/topic"}, http.StatusCreated, &n)
	if strings.Contains(n.URL, "secret") {
		t.Fatalf("notifier url leaked: %s", n.URL)
	}
	var all []map[string]any
	h.call(s, http.MethodGet, "/api/v1/notifiers", nil, http.StatusOK, &all)
	if len(all) != 1 {
		t.Fatal("list")
	}
	// SSRF: metadatos cloud y su forma NAT64 se bloquean y se auditan.
	for _, u := range []string{
		"generic://169.254.169.254/latest/meta-data?disabletls=yes",
		"generic://[64:ff9b::a9fe:a9fe]/latest?disabletls=yes",
	} {
		r := h.call(s, http.MethodPost, "/api/v1/notifiers/test", map[string]any{"url": u}, http.StatusBadGateway, nil)
		if strings.Contains(string(r.body), "169.254") {
			t.Fatalf("error leaks the target: %s", r.body)
		}
	}
	if h.audit.count(out.AuditSSRFBlocked, out.OutcomeDenied) < 2 {
		t.Fatal("ssrf.blocked audited")
	}
	// notifierTestLimiter (3/min en el arnés): la cuarta petición es 429.
	h.call(s, http.MethodPost, "/api/v1/notifiers/test", map[string]any{"url": "generic://10.0.0.1/x?disabletls=yes"}, http.StatusBadGateway, nil)
	r := h.do(req{method: http.MethodPost, path: "/api/v1/notifiers/test", body: map[string]any{"url": "generic://10.0.0.1/x"}, headers: bearer(s.token)})
	if r.status != http.StatusTooManyRequests || r.header.Get("Retry-After") == "" {
		t.Fatalf("rate limit: %d", r.status)
	}
	h.call(s, http.MethodDelete, "/api/v1/notifiers/"+n.ID, nil, http.StatusNoContent, nil)
}

func mustTenant(t *testing.T, id string) vo.TenantID {
	t.Helper()
	tid, err := vo.ParseTenantID(id)
	if err != nil {
		t.Fatal(err)
	}
	return tid
}

func TestDemoSeedIsIdempotent(t *testing.T) {
	h := newHarness(t)
	seeder := usecases.NewDemoSeedUseCase(h.auth, h.transfer, "demodemo")
	for range 2 {
		if err := seeder.SeedDemo(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	r := h.do(req{method: http.MethodPost, path: "/api/v1/users/login", body: map[string]any{
		"username": usecases.DemoEmail, "password": "demodemo",
	}})
	if r.status != http.StatusOK {
		t.Fatalf("demo login: %d %s", r.status, r.body)
	}
	var lr loginResult
	r.json(t, &lr)
	var list listResp
	r = h.do(req{method: http.MethodGet, path: "/api/v1/entities?isLocation=false", headers: bearer(lr.Token)})
	r.json(t, &list)
	if list.Total != 6 {
		t.Fatalf("demo items: %d (seeding twice must not duplicate)", list.Total)
	}
	// Una BRAVOHOME_DEMO_PASSWORD de menos de 8 caracteres es un error de
	// configuración (mínimo NIST SP 800-63B), exista o no la cuenta.
	short := usecases.NewDemoSeedUseCase(h.auth, h.transfer, "short")
	if err := short.SeedDemo(context.Background()); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("short demo password: %v", err)
	}
}

func TestHousekeepingPurgesStaleExports(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	var job jobResp
	h.call(s, http.MethodPost, "/api/v1/group/exports", nil, http.StatusAccepted, &job)
	job = h.waitJob(s, job.ID, nil)
	if job.Status != "completed" {
		t.Fatalf("export %+v", job)
	}
	key := transfer.ExportKey(mustTenant(t, s.group), vo.MustParseID(job.ID))
	if ok, _ := h.blobs.Exists(context.Background(), key); !ok {
		t.Fatal("artifact stored")
	}
	hk, err := usecases.NewHousekeepingUseCase(h.repos.Tokens, h.repos.Invitations, h.cdeps, h.transfer, usecases.CollectionOptions{AutoIncrementAssetID: true})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := hk.PurgeStaleExports(context.Background(), h.clock.Now().Add(6*24*time.Hour)); err != nil || n != 0 {
		t.Fatalf("recent jobs are kept: %d %v", n, err)
	}
	if n, err := hk.PurgeStaleExports(context.Background(), h.clock.Now().Add(8*24*time.Hour)); err != nil || n != 1 {
		t.Fatalf("stale job purged: %d %v", n, err)
	}
	if ok, _ := h.blobs.Exists(context.Background(), key); ok {
		t.Fatal("artifact deleted with the job")
	}
	h.call(s, http.MethodGet, "/api/v1/group/exports/"+job.ID, nil, http.StatusNotFound, nil)
	if n, err := hk.EnsureAllAssetIDs(context.Background()); err != nil || n != 0 {
		t.Fatalf("all entities already have asset ids: %d %v", n, err)
	}
}
