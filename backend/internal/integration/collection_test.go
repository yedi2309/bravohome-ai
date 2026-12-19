package integration

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// session es un usuario registrado con su token y su colección por defecto.
type session struct {
	email string
	token string
	group string
}

func (h *harness) newSession(email string) session {
	h.t.Helper()
	h.register(email)
	lr := h.login(email, false)
	_, self := h.self(lr.Token)
	return session{email: email, token: lr.Token, group: self["defaultGroupId"].(string)}
}

// call hace una petición autenticada y decodifica la respuesta si out no es nil.
func (h *harness) call(s session, method, path string, body any, wantStatus int, out any) resp {
	h.t.Helper()
	r := h.do(req{method: method, path: path, body: body, headers: bearer(s.token)})
	if r.status != wantStatus {
		h.t.Fatalf("%s %s: status %d, want %d: %s", method, path, r.status, wantStatus, r.body)
	}
	if out != nil {
		r.json(h.t, out)
	}
	return r
}

type idName struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	IsLocation bool   `json:"isLocation"`
}

// types devuelve los IDs de los tipos Item y Location de la colección.
func (h *harness) types(s session) (item, location string) {
	h.t.Helper()
	var ts []idName
	h.call(s, http.MethodGet, "/api/v1/entity-types", nil, http.StatusOK, &ts)
	for _, t := range ts {
		if t.IsLocation {
			location = t.ID
		} else {
			item = t.ID
		}
	}
	return item, location
}

type entityResp struct {
	ID                  string   `json:"id"`
	AssetID             string   `json:"assetId"`
	Name                string   `json:"name"`
	IsLocation          bool     `json:"isLocation"`
	ParentID            *string  `json:"parentId"`
	LocationID          *string  `json:"locationId"`
	EffectiveLocationID *string  `json:"effectiveLocationId"`
	Quantity            float64  `json:"quantity"`
	Archived            bool     `json:"archived"`
	TagIDs              []string `json:"tagIds"`
	PurchasePrice       float64  `json:"purchasePrice"`
	Fields              []struct {
		Name      string `json:"name"`
		TextValue string `json:"textValue"`
	} `json:"fields"`
}

func (h *harness) createEntity(s session, body map[string]any) entityResp {
	h.t.Helper()
	var e entityResp
	h.call(s, http.MethodPost, "/api/v1/entities", body, http.StatusCreated, &e)
	return e
}

type listResp struct {
	Items      []entityResp `json:"items"`
	Total      int          `json:"total"`
	TotalPrice float64      `json:"totalPrice"`
}

func TestEntityLifecycle(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	item, loc := h.types(s)

	// Crear ubicación y artículo dentro con etiqueta.
	garage := h.createEntity(s, map[string]any{"name": "Trastero", "entityTypeId": loc})
	var tag idName
	h.call(s, http.MethodPost, "/api/v1/tags", map[string]any{"name": "Herramientas", "color": "#1B365D"}, http.StatusCreated, &tag)
	drill := h.createEntity(s, map[string]any{
		"name": "Taladro percutor", "entityTypeId": item, "parentId": garage.ID,
		"tagIds": []string{tag.ID}, "purchasePrice": 89.9, "manufacturer": "Bosch",
	})
	if drill.Quantity != 1 || drill.AssetID == "" || drill.AssetID == "000-000" {
		t.Fatalf("defaults: quantity=%v asset=%q", drill.Quantity, drill.AssetID)
	}
	if drill.EffectiveLocationID == nil || *drill.EffectiveLocationID != garage.ID {
		t.Fatal("effective location must be the parent location")
	}
	if len(drill.TagIDs) != 1 || drill.TagIDs[0] != tag.ID {
		t.Fatalf("tags: %v", drill.TagIDs)
	}

	// Búsqueda sin acentos y por Asset ID.
	var l listResp
	h.call(s, http.MethodGet, "/api/v1/entities?q=PERCUTOR", nil, http.StatusOK, &l)
	if l.Total != 1 || l.Items[0].ID != drill.ID || l.TotalPrice != 89.9 {
		t.Fatalf("search: %+v", l)
	}
	h.call(s, http.MethodGet, "/api/v1/entities?q=%23"+drill.AssetID, nil, http.StatusOK, &l)
	if l.Total != 1 || l.Items[0].ID != drill.ID {
		t.Fatalf("asset search: %+v", l)
	}
	h.call(s, http.MethodGet, "/api/v1/entities?isLocation=false&tags="+tag.ID, nil, http.StatusOK, &l)
	if l.Total != 1 {
		t.Fatalf("tag filter: %+v", l)
	}
	var assets listResp
	h.call(s, http.MethodGet, "/api/v1/assets/"+drill.AssetID, nil, http.StatusOK, &assets)
	if len(assets.Items) != 1 || assets.Items[0].ID != drill.ID {
		t.Fatalf("asset resolve: %+v", assets)
	}

	// PUT con campo personalizado, PATCH y miga de pan.
	var updated entityResp
	h.call(s, http.MethodPut, "/api/v1/entities/"+drill.ID, map[string]any{
		"name": "Taladro", "entityTypeId": item, "parentId": garage.ID, "quantity": 2,
		"purchaseDate": "2024-01-15", "purchasePrice": 100, "tagIds": []string{},
		"fields": []map[string]any{{"name": "Voltaje", "type": "text", "textValue": "18V"}},
	}, http.StatusOK, &updated)
	if updated.Quantity != 2 || len(updated.TagIDs) != 0 || len(updated.Fields) != 1 || updated.AssetID != drill.AssetID {
		t.Fatalf("update: %+v", updated)
	}
	var patched entityResp
	h.call(s, http.MethodPatch, "/api/v1/entities/"+drill.ID, map[string]any{"archived": true, "parentId": nil}, http.StatusOK, &patched)
	if !patched.Archived || patched.ParentID != nil || patched.Quantity != 2 {
		t.Fatalf("patch: %+v", patched)
	}
	h.call(s, http.MethodPatch, "/api/v1/entities/"+drill.ID, map[string]any{"parentId": garage.ID}, http.StatusOK, nil)
	var path []idName
	h.call(s, http.MethodGet, "/api/v1/entities/"+drill.ID+"/path", nil, http.StatusOK, &path)
	if len(path) != 2 || path[0].ID != garage.ID || path[1].ID != drill.ID {
		t.Fatalf("path: %+v", path)
	}

	// Archivados ocultos por defecto.
	h.call(s, http.MethodGet, "/api/v1/entities?q=taladro", nil, http.StatusOK, &l)
	if l.Total != 0 {
		t.Fatal("archived entities must be hidden by default")
	}
	h.call(s, http.MethodGet, "/api/v1/entities?q=taladro&includeArchived=true", nil, http.StatusOK, &l)
	if l.Total != 1 {
		t.Fatal("includeArchived must show them")
	}

	// Campos personalizados y árbol.
	var names []string
	h.call(s, http.MethodGet, "/api/v1/entities/fields", nil, http.StatusOK, &names)
	if len(names) != 1 || names[0] != "Voltaje" {
		t.Fatalf("fields: %v", names)
	}
	var values struct {
		Values []string `json:"values"`
	}
	h.call(s, http.MethodGet, "/api/v1/entities/fields/values?field=Voltaje", nil, http.StatusOK, &values)
	if len(values.Values) != 1 || values.Values[0] != "18V" {
		t.Fatalf("values: %v", values)
	}
	var tree []struct {
		ID       string `json:"id"`
		Children []struct {
			ID string `json:"id"`
		} `json:"children"`
	}
	h.call(s, http.MethodGet, "/api/v1/entities/tree?withItems=true", nil, http.StatusOK, &tree)
	found := false
	for _, n := range tree {
		if n.ID == garage.ID && len(n.Children) == 1 && n.Children[0].ID == drill.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("tree must nest the drill under the garage")
	}

	// Duplicar y borrar.
	var dup entityResp
	h.call(s, http.MethodPost, "/api/v1/entities/"+drill.ID+"/duplicate", map[string]any{
		"copyCustomFields": true, "copyPrefix": "Copia de ",
	}, http.StatusCreated, &dup)
	if dup.ID == drill.ID || dup.Name != "Copia de Taladro" || dup.AssetID == drill.AssetID || len(dup.Fields) != 1 {
		t.Fatalf("duplicate: %+v", dup)
	}
	h.call(s, http.MethodDelete, "/api/v1/entities/"+dup.ID, nil, http.StatusNoContent, nil)
	h.call(s, http.MethodGet, "/api/v1/entities/"+dup.ID, nil, http.StatusNotFound, nil)
}

func TestEntityValidationAndMassAssignment(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	item, _ := h.types(s)
	bad := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"unknown field (BOPLA)", map[string]any{"name": "x", "entityTypeId": item, "groupId": s.group}, "groupId"},
		{"asset id not settable on create", map[string]any{"name": "x", "entityTypeId": item, "assetId": "000-999"}, "assetId"},
		{"missing name", map[string]any{"entityTypeId": item}, "name"},
		{"missing type", map[string]any{"name": "x"}, "entityTypeId"},
		{"negative price", map[string]any{"name": "x", "entityTypeId": item, "purchasePrice": -1}, "purchasePrice"},
		{"invalid icon", map[string]any{"name": "x", "entityTypeId": item, "icon": "<svg>"}, "icon"},
		{"location override without parent", map[string]any{"name": "x", "entityTypeId": item, "locationId": item}, "locationId"},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			r := h.do(req{method: http.MethodPost, path: "/api/v1/entities", body: c.body, headers: bearer(s.token)})
			if r.status != http.StatusBadRequest {
				t.Fatalf("status %d: %s", r.status, r.body)
			}
			if _, ok := errorFields(t, r)[c.field]; !ok {
				t.Fatalf("expected error on %q: %s", c.field, r.body)
			}
		})
	}
	h.call(s, http.MethodGet, "/api/v1/entities/not-a-uuid", nil, http.StatusBadRequest, nil)
	h.call(s, http.MethodGet, "/api/v1/entities?orderBy=password", nil, http.StatusBadRequest, nil)
}

func TestLocationOverrideAndCycles(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	item, loc := h.types(s)
	office := h.createEntity(s, map[string]any{"name": "Oficina", "entityTypeId": loc})
	shelf := h.createEntity(s, map[string]any{"name": "Estantería", "entityTypeId": loc})
	desk := h.createEntity(s, map[string]any{"name": "Escritorio", "entityTypeId": item, "parentId": office.ID})

	// Override permitido: padre artículo, ubicación distinta.
	lamp := h.createEntity(s, map[string]any{"name": "Lámpara", "entityTypeId": item, "parentId": desk.ID, "locationId": shelf.ID})
	if lamp.EffectiveLocationID == nil || *lamp.EffectiveLocationID != shelf.ID {
		t.Fatal("override must define the effective location")
	}
	// Override prohibido si el padre es una ubicación.
	r := h.do(req{method: http.MethodPost, path: "/api/v1/entities", headers: bearer(s.token), body: map[string]any{
		"name": "x", "entityTypeId": item, "parentId": office.ID, "locationId": shelf.ID,
	}})
	if r.status != http.StatusBadRequest {
		t.Fatalf("override under a location must fail: %d", r.status)
	}
	// Ciclo: el escritorio no puede colgar de la lámpara (su hija).
	r = h.do(req{method: http.MethodPatch, path: "/api/v1/entities/" + desk.ID, headers: bearer(s.token), body: map[string]any{"parentId": lamp.ID}})
	if r.status != http.StatusBadRequest {
		t.Fatalf("cycle must be rejected: %d %s", r.status, r.body)
	}
	// Una ubicación usada como override no puede convertirse en artículo.
	r = h.do(req{method: http.MethodPut, path: "/api/v1/entities/" + shelf.ID, headers: bearer(s.token), body: map[string]any{
		"name": "Estantería", "entityTypeId": item,
	}})
	if r.status != http.StatusBadRequest {
		t.Fatalf("type change must be rejected: %d %s", r.status, r.body)
	}
	// syncChildEntityLocations limpia el override de los hijos.
	h.call(s, http.MethodPut, "/api/v1/entities/"+desk.ID, map[string]any{
		"name": "Escritorio", "entityTypeId": item, "parentId": office.ID, "syncChildEntityLocations": true, "quantity": 1,
	}, http.StatusOK, nil)
	var got entityResp
	h.call(s, http.MethodGet, "/api/v1/entities/"+lamp.ID, nil, http.StatusOK, &got)
	if got.LocationID != nil || got.EffectiveLocationID == nil || *got.EffectiveLocationID != office.ID {
		t.Fatalf("sync must clear the child override: %+v", got)
	}
}

func TestCrossTenantAccessIsBlocked(t *testing.T) {
	h := newHarness(t)
	ana, bob := h.newSession("ana@example.com"), h.newSession("bob@example.com")
	item, loc := h.types(ana)
	bobItem, _ := h.types(bob)
	room := h.createEntity(ana, map[string]any{"name": "Salón", "entityTypeId": loc})
	tv := h.createEntity(ana, map[string]any{"name": "Televisor", "entityTypeId": item, "parentId": room.ID})
	var tag idName
	h.call(ana, http.MethodPost, "/api/v1/tags", map[string]any{"name": "Privado"}, http.StatusCreated, &tag)
	var m struct {
		ID string `json:"id"`
	}
	h.call(ana, http.MethodPost, "/api/v1/entities/"+tv.ID+"/maintenance", map[string]any{
		"name": "Limpiar", "scheduledDate": "2027-01-01",
	}, http.StatusCreated, &m)

	// Lectura y escritura directa: 404, sin revelar existencia.
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/entities/" + tv.ID},
		{http.MethodDelete, "/api/v1/entities/" + tv.ID},
		{http.MethodGet, "/api/v1/entities/" + tv.ID + "/path"},
		{http.MethodGet, "/api/v1/entities/" + tv.ID + "/maintenance"},
		{http.MethodGet, "/api/v1/tags/" + tag.ID},
		{http.MethodDelete, "/api/v1/tags/" + tag.ID},
		{http.MethodDelete, "/api/v1/maintenance/" + m.ID},
		{http.MethodDelete, "/api/v1/entity-types/" + item},
	} {
		r := h.do(req{method: c.method, path: c.path, headers: bearer(bob.token)})
		if r.status != http.StatusNotFound {
			t.Errorf("%s %s by another tenant: %d", c.method, c.path, r.status)
		}
	}
	// Referencias a datos ajenos dentro del cuerpo: 400 del campo.
	for _, body := range []map[string]any{
		{"name": "x", "entityTypeId": item},
		{"name": "x", "entityTypeId": bobItem, "parentId": room.ID},
		{"name": "x", "entityTypeId": bobItem, "tagIds": []string{tag.ID}},
	} {
		r := h.do(req{method: http.MethodPost, path: "/api/v1/entities", body: body, headers: bearer(bob.token)})
		if r.status != http.StatusBadRequest {
			t.Errorf("foreign reference %v: %d %s", body, r.status, r.body)
		}
	}
	// X-Tenant de una colección ajena: 403.
	r := h.do(req{method: http.MethodGet, path: "/api/v1/entities", headers: map[string]string{
		"Authorization": "Bearer " + bob.token, "X-Tenant": ana.group,
	}})
	if r.status != http.StatusForbidden {
		t.Fatalf("foreign X-Tenant: %d", r.status)
	}
	// Búsqueda y listados nunca mezclan colecciones.
	var l listResp
	h.call(bob, http.MethodGet, "/api/v1/entities?q=televisor", nil, http.StatusOK, &l)
	if l.Total != 0 {
		t.Fatal("search leaked another tenant's entity")
	}
	var ms []any
	h.call(bob, http.MethodGet, "/api/v1/maintenance", nil, http.StatusOK, &ms)
	if len(ms) != 0 {
		t.Fatal("maintenance leaked across tenants")
	}
}

func TestTagHierarchyRules(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	ids := make([]string, 0, 5)
	var parent any
	for i := range 5 {
		var tag idName
		h.call(s, http.MethodPost, "/api/v1/tags", map[string]any{"name": fmt.Sprintf("Nivel %d", i+1), "parentId": parent}, http.StatusCreated, &tag)
		ids = append(ids, tag.ID)
		parent = tag.ID
	}
	// Sexto nivel: rechazado.
	r := h.do(req{method: http.MethodPost, path: "/api/v1/tags", headers: bearer(s.token), body: map[string]any{"name": "Nivel 6", "parentId": ids[4]}})
	if r.status != http.StatusBadRequest {
		t.Fatalf("depth 6 must fail: %d", r.status)
	}
	// Ciclo: la raíz no puede colgar de su descendiente.
	r = h.do(req{method: http.MethodPut, path: "/api/v1/tags/" + ids[0], headers: bearer(s.token), body: map[string]any{"name": "Nivel 1", "parentId": ids[2]}})
	if r.status != http.StatusBadRequest {
		t.Fatalf("cycle must fail: %d", r.status)
	}
	// Color inválido.
	r = h.do(req{method: http.MethodPost, path: "/api/v1/tags", headers: bearer(s.token), body: map[string]any{"name": "x", "color": "red"}})
	if r.status != http.StatusBadRequest {
		t.Fatalf("invalid color must fail: %d", r.status)
	}
	// Borrar un nivel intermedio deja a la hija como raíz.
	h.call(s, http.MethodDelete, "/api/v1/tags/"+ids[1], nil, http.StatusNoContent, nil)
	var tag struct {
		ParentID *string `json:"parentId"`
	}
	h.call(s, http.MethodGet, "/api/v1/tags/"+ids[2], nil, http.StatusOK, &tag)
	if tag.ParentID != nil {
		t.Fatal("orphaned tag must become a root")
	}
}

func TestEntityTypesAndTemplates(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	item, loc := h.types(s)
	shelf := h.createEntity(s, map[string]any{"name": "Estante", "entityTypeId": loc})

	// Tipo en uso: no se borra ni cambia is_location.
	h.createEntity(s, map[string]any{"name": "Libro", "entityTypeId": item})
	h.call(s, http.MethodDelete, "/api/v1/entity-types/"+item, nil, http.StatusConflict, nil)
	h.call(s, http.MethodPut, "/api/v1/entity-types/"+item, map[string]any{"name": "Item", "isLocation": true}, http.StatusBadRequest, nil)
	var vehicle idName
	h.call(s, http.MethodPost, "/api/v1/entity-types", map[string]any{"name": "Vehículo", "icon": "mdi:car"}, http.StatusCreated, &vehicle)
	h.call(s, http.MethodDelete, "/api/v1/entity-types/"+vehicle.ID, nil, http.StatusNoContent, nil)

	// Plantilla con ubicación y campo por defecto.
	var tmpl idName
	h.call(s, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Libro", "defaultName": "Libro sin título", "defaultLocationId": shelf.ID,
		"fields": []map[string]any{{"name": "ISBN", "type": "text"}},
	}, http.StatusCreated, &tmpl)
	h.call(s, http.MethodPost, "/api/v1/templates", map[string]any{"name": "Mal", "defaultLocationId": item}, http.StatusBadRequest, nil)
	var created entityResp
	h.call(s, http.MethodPost, "/api/v1/templates/"+tmpl.ID+"/create-item", map[string]any{}, http.StatusCreated, &created)
	if created.Name != "Libro sin título" || created.ParentID == nil || *created.ParentID != shelf.ID || len(created.Fields) != 1 {
		t.Fatalf("create-item: %+v", created)
	}
	var list []idName
	h.call(s, http.MethodGet, "/api/v1/templates", nil, http.StatusOK, &list)
	if len(list) != 1 {
		t.Fatalf("templates: %v", list)
	}
	h.call(s, http.MethodDelete, "/api/v1/templates/"+tmpl.ID, nil, http.StatusNoContent, nil)
	h.call(s, http.MethodGet, "/api/v1/templates/"+tmpl.ID, nil, http.StatusNotFound, nil)
}

func TestMaintenanceLifecycle(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	item, _ := h.types(s)
	boiler := h.createEntity(s, map[string]any{"name": "Caldera", "entityTypeId": item})
	type mResp struct {
		ID            string `json:"id"`
		Status        string `json:"status"`
		EntityName    string `json:"entityName"`
		CompletedDate string `json:"completedDate"`
	}
	var m mResp
	h.call(s, http.MethodPost, "/api/v1/entities/"+boiler.ID+"/maintenance", map[string]any{
		"name": "Revisión anual", "scheduledDate": "2027-03-01", "cost": 80,
	}, http.StatusCreated, &m)
	if m.Status != "scheduled" || m.EntityName != "Caldera" {
		t.Fatalf("create: %+v", m)
	}
	h.call(s, http.MethodPost, "/api/v1/entities/"+boiler.ID+"/maintenance", map[string]any{"name": "Sin fecha"}, http.StatusBadRequest, nil)

	var list []mResp
	h.call(s, http.MethodGet, "/api/v1/maintenance?status=scheduled", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].EntityName != "Caldera" {
		t.Fatalf("list: %+v", list)
	}
	h.call(s, http.MethodPut, "/api/v1/maintenance/"+m.ID, map[string]any{
		"name": "Revisión anual", "scheduledDate": "2027-03-01", "completedDate": "2027-03-02",
	}, http.StatusOK, &m)
	if m.Status != "completed" {
		t.Fatalf("complete: %+v", m)
	}
	h.call(s, http.MethodGet, "/api/v1/entities/"+boiler.ID+"/maintenance?status=scheduled", nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatal("completed entry must not be listed as scheduled")
	}
	h.call(s, http.MethodGet, "/api/v1/maintenance?status=bogus", nil, http.StatusBadRequest, nil)
	h.call(s, http.MethodDelete, "/api/v1/maintenance/"+m.ID, nil, http.StatusNoContent, nil)
}

func TestGroupsMembersAndInvitations(t *testing.T) {
	h := newHarness(t)
	ana, bob := h.newSession("ana@example.com"), h.newSession("bob@example.com")

	// Ana invita a Bob a su colección.
	var inv struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	h.call(ana, http.MethodPost, "/api/v1/groups/invitations", map[string]any{
		"uses": 1, "expiresAt": time.Now().Add(24 * time.Hour),
	}, http.StatusCreated, &inv)
	h.call(ana, http.MethodPost, "/api/v1/groups/invitations", map[string]any{
		"uses": 101, "expiresAt": time.Now().Add(time.Hour),
	}, http.StatusBadRequest, nil)
	var g struct {
		ID   string `json:"id"`
		Role string `json:"role"`
	}
	h.call(bob, http.MethodPost, "/api/v1/groups/invitations/"+inv.Token, nil, http.StatusOK, &g)
	if g.ID != ana.group || g.Role != "user" {
		t.Fatalf("accept: %+v", g)
	}
	// Token agotado.
	carol := h.newSession("carol@example.com")
	h.call(carol, http.MethodPost, "/api/v1/groups/invitations/"+inv.Token, nil, http.StatusNotFound, nil)

	var all []struct {
		ID string `json:"id"`
	}
	h.call(bob, http.MethodGet, "/api/v1/groups/all", nil, http.StatusOK, &all)
	if len(all) != 2 {
		t.Fatalf("bob must belong to 2 collections: %v", all)
	}

	// Bob trabaja en la colección de Ana con X-Tenant, pero no la administra.
	asBob := func(method, path string, body any) resp {
		return h.do(req{method: method, path: path, body: body, headers: map[string]string{
			"Authorization": "Bearer " + bob.token, "X-Tenant": ana.group,
		}})
	}
	if r := asBob(http.MethodGet, "/api/v1/groups/members", nil); r.status != http.StatusOK {
		t.Fatalf("member list: %d", r.status)
	}
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/api/v1/groups", map[string]any{"name": "Mía"}},
		{http.MethodDelete, "/api/v1/groups", nil},
		{http.MethodPost, "/api/v1/groups/invitations", map[string]any{"uses": 1, "expiresAt": time.Now().Add(time.Hour)}},
	} {
		if r := asBob(c.method, c.path, c.body); r.status != http.StatusForbidden {
			t.Errorf("%s %s by member: %d", c.method, c.path, r.status)
		}
	}

	// Ana edita, no puede expulsarse siendo la única propietaria y expulsa a Bob.
	var upd struct {
		Name     string `json:"name"`
		Currency string `json:"currency"`
	}
	h.call(ana, http.MethodPut, "/api/v1/groups", map[string]any{"name": "Casa de Ana", "currency": "usd"}, http.StatusOK, &upd)
	if upd.Name != "Casa de Ana" || upd.Currency != "USD" {
		t.Fatalf("update: %+v", upd)
	}
	anaID := mustUser(t, h, ana.email).String()
	h.call(ana, http.MethodDelete, "/api/v1/groups/members/"+anaID, nil, http.StatusBadRequest, nil)
	bobID := mustUser(t, h, bob.email).String()
	h.call(ana, http.MethodDelete, "/api/v1/groups/members/"+bobID, nil, http.StatusNoContent, nil)
	if r := asBob(http.MethodGet, "/api/v1/entities", nil); r.status != http.StatusForbidden {
		t.Fatalf("removed member must lose access: %d", r.status)
	}
	if h.audit.count("group.member.removed", "") != 1 {
		t.Fatal("member removal must be audited")
	}
}

func TestGroupCreateAndDelete(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")

	// Última colección: no se puede borrar.
	h.call(ana, http.MethodDelete, "/api/v1/groups", nil, http.StatusBadRequest, nil)

	var g struct {
		ID   string `json:"id"`
		Role string `json:"role"`
	}
	h.call(ana, http.MethodPost, "/api/v1/groups", map[string]any{"name": "Oficina", "currency": "EUR"}, http.StatusCreated, &g)
	if g.Role != "owner" {
		t.Fatalf("creator must be owner: %+v", g)
	}
	// La nueva colección viene inicializada (bootstrap).
	var ts []idName
	r := h.do(req{method: http.MethodGet, path: "/api/v1/entity-types", headers: map[string]string{
		"Authorization": "Bearer " + ana.token, "X-Tenant": g.ID,
	}})
	r.json(t, &ts)
	if len(ts) != 2 {
		t.Fatalf("bootstrap types: %v", ts)
	}
	// Borrar la colección por defecto reasigna la colección por defecto.
	h.call(ana, http.MethodDelete, "/api/v1/groups", nil, http.StatusNoContent, nil)
	_, self := h.self(ana.token)
	if self["defaultGroupId"] != g.ID {
		t.Fatalf("default group must move to the remaining collection: %v", self["defaultGroupId"])
	}
	if h.audit.count("group.deleted", "") != 1 {
		t.Fatal("group deletion must be audited")
	}
}

func TestGroupStatistics(t *testing.T) {
	h := newHarness(t)
	s := h.newSession("ana@example.com")
	item, loc := h.types(s)
	room := h.createEntity(s, map[string]any{"name": "Despacho", "entityTypeId": loc})
	var tag idName
	h.call(s, http.MethodPost, "/api/v1/tags", map[string]any{"name": "Informática"}, http.StatusCreated, &tag)
	laptop := h.createEntity(s, map[string]any{"name": "Portátil", "entityTypeId": item, "parentId": room.ID, "tagIds": []string{tag.ID}, "purchasePrice": 1000})
	h.call(s, http.MethodPut, "/api/v1/entities/"+laptop.ID, map[string]any{
		"name": "Portátil", "entityTypeId": item, "parentId": room.ID, "tagIds": []string{tag.ID}, "quantity": 1,
		"purchasePrice": 1000, "purchaseDate": "2026-01-10", "lifetimeWarranty": true,
	}, http.StatusOK, nil)
	sold := h.createEntity(s, map[string]any{"name": "Móvil viejo", "entityTypeId": item, "parentId": room.ID, "purchasePrice": 300})
	h.call(s, http.MethodPut, "/api/v1/entities/"+sold.ID, map[string]any{
		"name": "Móvil viejo", "entityTypeId": item, "parentId": room.ID, "quantity": 1, "purchasePrice": 300,
		"purchaseDate": "2025-05-01", "soldTo": "Vecino", "soldPrice": 50,
	}, http.StatusOK, nil)

	var st struct {
		TotalUsers, TotalItems, TotalLocations, TotalTags, TotalWithWarranty int
		TotalItemPrice                                                       float64
	}
	h.call(s, http.MethodGet, "/api/v1/groups/statistics", nil, http.StatusOK, &st)
	if st.TotalUsers != 1 || st.TotalItems != 2 || st.TotalLocations != 9 || st.TotalTags != 7 || st.TotalItemPrice != 1000 || st.TotalWithWarranty != 1 {
		t.Fatalf("statistics: %+v", st)
	}
	// Un artículo sin precio cuenta como artículo aunque no sume valor.
	h.createEntity(s, map[string]any{"name": "Cable", "entityTypeId": item, "parentId": room.ID})
	var byLoc []struct {
		ID    string  `json:"id"`
		Total float64 `json:"total"`
		Count int     `json:"count"`
	}
	h.call(s, http.MethodGet, "/api/v1/groups/statistics/locations", nil, http.StatusOK, &byLoc)
	if len(byLoc) != 9 || byLoc[0].ID != room.ID || byLoc[0].Total != 1000 || byLoc[0].Count != 2 {
		t.Fatalf("by location: %+v", byLoc)
	}
	for _, l := range byLoc[1:] {
		if l.Count != 0 || l.Total != 0 {
			t.Fatalf("empty location must report no items: %+v", l)
		}
	}
	h.call(s, http.MethodGet, "/api/v1/groups/statistics/tags", nil, http.StatusOK, &byLoc)
	if byLoc[0].ID != tag.ID || byLoc[0].Total != 1000 || byLoc[0].Count != 1 {
		t.Fatalf("by tag: %+v", byLoc)
	}
	var series struct {
		Entries []struct {
			Date  string  `json:"date"`
			Value float64 `json:"value"`
		} `json:"entries"`
	}
	h.call(s, http.MethodGet, "/api/v1/groups/statistics/purchase-price?start=2026-01-01&end=2026-12-31", nil, http.StatusOK, &series)
	if len(series.Entries) != 2 || series.Entries[0].Value != 300 || series.Entries[1].Value != 1300 {
		t.Fatalf("series: %+v", series)
	}
	h.call(s, http.MethodGet, "/api/v1/groups/statistics/purchase-price?start=2027-01-01&end=2026-01-01", nil, http.StatusBadRequest, nil)
}

func TestCurrenciesArePublicAndCached(t *testing.T) {
	h := newHarness(t)
	r := h.do(req{method: http.MethodGet, path: "/api/v1/currencies"})
	if r.status != http.StatusOK || r.header.Get("Cache-Control") != "public, max-age=600" {
		t.Fatalf("currencies: %d %q", r.status, r.header.Get("Cache-Control"))
	}
	var cs []struct {
		Code string `json:"code"`
	}
	r.json(t, &cs)
	if len(cs) < 40 {
		t.Fatalf("expected the ISO 4217 list, got %d", len(cs))
	}
}

func TestCollectionRoutesRequireAuth(t *testing.T) {
	h := newHarness(t)
	for _, p := range []string{"/api/v1/entities", "/api/v1/tags", "/api/v1/groups", "/api/v1/maintenance", "/api/v1/entity-types", "/api/v1/templates", "/api/v1/ws/events"} {
		if r := h.do(req{method: http.MethodGet, path: p}); r.status != http.StatusUnauthorized {
			t.Errorf("%s without credentials: %d", p, r.status)
		}
	}
}
