package integration

import (
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// TestBOLASweepOverEveryParameterizedRoute (RNF-02, OWASP API1:2023).
//
// Recorre el router real con chi.Walk y, para cada ruta con parámetros,
// lanza la petición como Bob con los identificadores de recursos de Ana.
// Bob envía cuerpos válidos, así que lo único que puede rechazarle es la
// autorización: se exige 403 o 404 y que los datos de Ana sigan intactos.
// Una ruta nueva con parámetros que no esté en fill hace fallar el test.
func TestBOLASweepOverEveryParameterizedRoute(t *testing.T) {
	// Arrange: Ana crea un recurso de cada tipo.
	h := newHarness(t)
	ana, bob := h.newSession("ana@example.com"), h.newSession("bob@example.com")
	item, loc := h.types(ana)
	bobItem, bobLoc := h.types(bob)
	garage := h.createEntity(ana, map[string]any{"name": "Garaje", "entityTypeId": loc})
	drill := h.createEntity(ana, map[string]any{"name": "Taladro", "entityTypeId": item, "parentId": garage.ID})
	bobThing := h.createEntity(bob, map[string]any{"name": "Cosa", "entityTypeId": bobItem})
	bobShelf := h.createEntity(bob, map[string]any{"name": "Balda", "entityTypeId": bobLoc})
	var att, tag, etype, tmpl, inv, notif, key, label, maint idName
	if r := h.upload(ana, "/api/v1/entities/"+drill.ID+"/attachments", "file", "m.pdf", "application/pdf",
		[]byte("%PDF-1.4\ntrailer<<>>\n%%EOF\n"), map[string]string{"type": "manual"}, nil); r.status != http.StatusCreated {
		t.Fatalf("upload: %d %s", r.status, r.body)
	} else {
		r.json(t, &att)
	}
	h.call(ana, http.MethodPost, "/api/v1/tags", map[string]any{"name": "Privada"}, http.StatusCreated, &tag)
	h.call(ana, http.MethodPost, "/api/v1/entity-types", map[string]any{"name": "Vehículo"}, http.StatusCreated, &etype)
	h.call(ana, http.MethodPost, "/api/v1/templates", map[string]any{"name": "Libro"}, http.StatusCreated, &tmpl)
	h.call(ana, http.MethodPost, "/api/v1/groups/invitations", map[string]any{"uses": 1, "expiresAt": time.Now().Add(time.Hour)}, http.StatusCreated, &inv)
	h.call(ana, http.MethodPost, "/api/v1/notifiers", map[string]any{"name": "ntfy", "url": "ntfy://ntfy.sh/ana"}, http.StatusCreated, &notif)
	h.call(ana, http.MethodPost, "/api/v1/users/self/api-keys", map[string]any{"name": "CI"}, http.StatusCreated, &key)
	h.call(ana, http.MethodPost, "/api/v1/label-templates", labelBody("Privada", false), http.StatusCreated, &label)
	h.call(ana, http.MethodPost, "/api/v1/entities/"+drill.ID+"/maintenance", map[string]any{"name": "Engrasar", "scheduledDate": "2027-01-01"}, http.StatusCreated, &maint)
	var icon struct {
		Icon string `json:"icon"`
	}
	h.call(ana, http.MethodPost, "/api/v1/location-icons", map[string]any{"data": pngDataURL(t)}, http.StatusCreated, &icon)
	var job jobResp
	h.call(ana, http.MethodPost, "/api/v1/group/exports", nil, http.StatusAccepted, &job)
	job = h.waitJob(ana, job.ID, nil)
	anaID := mustUser(t, h, ana.email).String()

	// fill sustituye los parámetros de cada patrón por IDs de Ana.
	fill := map[string]string{
		"/api/v1/assets/{id}":                               "/api/v1/assets/" + drill.AssetID,
		"/api/v1/entities/{id}":                             "/api/v1/entities/" + drill.ID,
		"/api/v1/entities/{id}/attachments":                 "/api/v1/entities/" + drill.ID + "/attachments",
		"/api/v1/entities/{id}/attachments/external":        "/api/v1/entities/" + drill.ID + "/attachments/external",
		"/api/v1/entities/{id}/attachments/{attachment_id}": "/api/v1/entities/" + drill.ID + "/attachments/" + att.ID,
		"/api/v1/entities/{id}/duplicate":                   "/api/v1/entities/" + drill.ID + "/duplicate",
		"/api/v1/entities/{id}/maintenance":                 "/api/v1/entities/" + drill.ID + "/maintenance",
		"/api/v1/entities/{id}/path":                        "/api/v1/entities/" + drill.ID + "/path",
		"/api/v1/entity-types/{id}":                         "/api/v1/entity-types/" + etype.ID,
		"/api/v1/group/exports/{id}":                        "/api/v1/group/exports/" + job.ID,
		"/api/v1/group/exports/{id}/download":               "/api/v1/group/exports/" + job.ID + "/download",
		"/api/v1/groups/invitations/{id}":                   "/api/v1/groups/invitations/" + inv.ID,
		"/api/v1/groups/members/{user_id}":                  "/api/v1/groups/members/" + anaID,
		"/api/v1/label-templates/{id}":                      "/api/v1/label-templates/" + label.ID,
		"/api/v1/label-templates/{id}/duplicate":            "/api/v1/label-templates/" + label.ID + "/duplicate",
		"/api/v1/label-templates/{id}/preview":              "/api/v1/label-templates/" + label.ID + "/preview",
		"/api/v1/label-templates/{id}/print":                "/api/v1/label-templates/" + label.ID + "/print",
		"/api/v1/label-templates/{id}/print-locations":      "/api/v1/label-templates/" + label.ID + "/print-locations",
		"/api/v1/label-templates/{id}/render":               "/api/v1/label-templates/" + label.ID + "/render",
		"/api/v1/label-templates/{id}/render-assets":        "/api/v1/label-templates/" + label.ID + "/render-assets",
		"/api/v1/label-templates/{id}/render-locations":     "/api/v1/label-templates/" + label.ID + "/render-locations",
		"/api/v1/labelmaker/{kind}/{id}":                    "/api/v1/labelmaker/entity/" + drill.ID,
		"/api/v1/location-icons/{file}":                     "/api/v1/location-icons/" + strings.TrimPrefix(icon.Icon, "custom:"),
		"/api/v1/maintenance/{id}":                          "/api/v1/maintenance/" + maint.ID,
		"/api/v1/notifiers/{id}":                            "/api/v1/notifiers/" + notif.ID,
		"/api/v1/tags/{id}":                                 "/api/v1/tags/" + tag.ID,
		"/api/v1/templates/{id}":                            "/api/v1/templates/" + tmpl.ID,
		"/api/v1/templates/{id}/create-item":                "/api/v1/templates/" + tmpl.ID + "/create-item",
		"/api/v1/users/self/api-keys/{id}":                  "/api/v1/users/self/api-keys/" + key.ID,
	}
	// Excluidas a propósito: aceptar una invitación con su token secreto es
	// precisamente la forma legítima de entrar en otra colección.
	skip := map[string]bool{"POST /api/v1/groups/invitations/{token}": true}

	// Cuerpos válidos desde el punto de vista de Bob (sus propios IDs).
	render := map[string]any{"entityIds": []string{bobThing.ID}, "format": "png"}
	bodies := map[string]any{
		"PUT /api/v1/entities/{id}":                             map[string]any{"name": "x", "entityTypeId": bobItem, "tagIds": []string{}},
		"PATCH /api/v1/entities/{id}":                           map[string]any{"quantity": 1},
		"POST /api/v1/entities/{id}/attachments/external":       map[string]any{"title": "x", "url": "https://example.com/m.pdf"},
		"PUT /api/v1/entities/{id}/attachments/{attachment_id}": map[string]any{"title": "x", "type": "manual"},
		"POST /api/v1/entities/{id}/duplicate":                  map[string]any{},
		"POST /api/v1/entities/{id}/maintenance":                map[string]any{"name": "x", "scheduledDate": "2027-01-01"},
		"PUT /api/v1/entity-types/{id}":                         map[string]any{"name": "x"},
		"PUT /api/v1/label-templates/{id}":                      labelBody("x", false),
		"POST /api/v1/label-templates/{id}/print":               map[string]any{"items": []map[string]any{{"entityId": bobThing.ID, "copies": 1}}},
		"POST /api/v1/label-templates/{id}/print-locations":     map[string]any{"items": []map[string]any{{"entityId": bobShelf.ID, "copies": 1}}},
		"POST /api/v1/label-templates/{id}/render":              render,
		"POST /api/v1/label-templates/{id}/render-locations":    map[string]any{"entityIds": []string{bobShelf.ID}, "format": "png"},
		"POST /api/v1/label-templates/{id}/render-assets":       map[string]any{"from": "000-001", "to": "000-002", "format": "pdf"},
		"PUT /api/v1/maintenance/{id}":                          map[string]any{"name": "x", "scheduledDate": "2027-01-01"},
		"PUT /api/v1/notifiers/{id}":                            map[string]any{"name": "x", "isActive": true},
		"PUT /api/v1/tags/{id}":                                 map[string]any{"name": "x"},
		"PUT /api/v1/templates/{id}":                            map[string]any{"name": "x"},
		"POST /api/v1/templates/{id}/create-item":               map[string]any{},
	}

	ids := []string{drill.ID, att.ID, tag.ID, etype.ID, tmpl.ID, inv.ID, notif.ID, key.ID, label.ID, maint.ID, job.ID, anaID}

	// Act: recorrer el router.
	var routes []string
	err := chi.Walk(h.router.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(strings.ReplaceAll(route, "/*/", "/"), "/")
		if strings.HasPrefix(route, "/api/") && strings.Contains(route, "{") {
			routes = append(routes, method+" "+route)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(routes)

	// Assert: cada ruta rechaza a Bob con 403/404.
	checked := 0
	for _, k := range routes {
		if skip[k] {
			continue
		}
		method, pattern, _ := strings.Cut(k, " ")
		path, ok := fill[pattern]
		if !ok {
			t.Errorf("%s: route not covered by the BOLA sweep; add it to fill", k)
			continue
		}
		var r resp
		if method == http.MethodPost && pattern == "/api/v1/entities/{id}/attachments" {
			r = h.upload(bob, path, "file", "x.pdf", "application/pdf", []byte("%PDF-1.4\n%%EOF\n"), map[string]string{"type": "manual"}, nil)
		} else {
			r = h.do(req{method: method, path: path, body: bodies[k], headers: bearer(bob.token)})
		}
		checked++
		switch {
		case pattern == "/api/v1/assets/{id}":
			// Los Asset ID se numeran por colección: Bob resuelve el suyo.
			if strings.Contains(string(r.body), drill.ID) {
				t.Errorf("%s leaks another tenant's entity: %s", k, r.body)
			}
		case r.status == http.StatusNotFound || r.status == http.StatusForbidden:
		case r.status < 300:
			t.Errorf("%s as another tenant: %d %s", k, r.status, r.body)
		default:
			// Otro rechazo vale si no distingue "ajeno" de "inexistente".
			ghost := h.do(req{method: method, path: ghostPath(path, ids), body: bodies[k], headers: bearer(bob.token)})
			if ghost.status != r.status || string(ghost.body) != string(r.body) {
				t.Errorf("%s reveals existence: foreign=%d %s, missing=%d %s", k, r.status, r.body, ghost.status, ghost.body)
			}
		}
	}
	if checked < 40 {
		t.Fatalf("only %d operations checked; did chi.Walk change?", checked)
	}
	t.Logf("%d parameterized operations checked", checked)

	// Los datos de Ana siguen intactos.
	var e entityResp
	h.call(ana, http.MethodGet, "/api/v1/entities/"+drill.ID, nil, http.StatusOK, &e)
	if e.Name != "Taladro" {
		t.Fatalf("entity changed: %+v", e)
	}
	for _, p := range []string{"/api/v1/tags/" + tag.ID, "/api/v1/templates/" + tmpl.ID, "/api/v1/label-templates/" + label.ID, "/api/v1/group/exports/" + job.ID} {
		h.call(ana, http.MethodGet, p, nil, http.StatusOK, nil)
	}
	for p, want := range map[string]string{
		"/api/v1/notifiers": notif.ID, "/api/v1/users/self/api-keys": key.ID,
		"/api/v1/groups/invitations": inv.ID, "/api/v1/maintenance": maint.ID, "/api/v1/entity-types": etype.ID,
	} {
		if r := h.call(ana, http.MethodGet, p, nil, http.StatusOK, nil); !strings.Contains(string(r.body), want) {
			t.Errorf("%s lost %s", p, want)
		}
	}
}

// ghostPath cambia los IDs de Ana por IDs nuevos que no existen.
func ghostPath(path string, ids []string) string {
	for _, id := range ids {
		path = strings.ReplaceAll(path, id, vo.NewID().String())
	}
	return path
}
