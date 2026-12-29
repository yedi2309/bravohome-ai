package integration

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Inyección de fallos de base de datos (RNF-13, OWASP A10:2021 / CWE-209).
//
// faultInjector envuelve el driver SQLite y hace fallar la N-ésima
// operación (BEGIN, consulta o escritura) a partir de arm(N). El test
// recorre un escenario completo fallando cada operación por turno y
// comprueba que un error interno:
//   - llega al cliente como 500 con el cuerpo genérico, nunca como un 2xx
//     o un 4xx engañoso;
//   - no filtra el texto del error de la base de datos;
//   - no provoca pánicos y deja la colección utilizable.

// errInjected lleva un texto reconocible para detectar fugas en respuestas.
var errInjected = errors.New("injected-db-fault: SQLITE_IOERR on table secret_internal")

type faultInjector struct {
	mu     sync.Mutex
	ops    int
	failAt int
	fired  bool
	log    lockedBuffer
}

func (f *faultInjector) check() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ops++
	if f.failAt > 0 && f.ops == f.failAt {
		f.fired = true
		return errInjected
	}
	return nil
}

// arm reinicia el contador; n = 0 solo cuenta operaciones.
func (f *faultInjector) arm(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ops, f.failAt, f.fired = 0, n, false
}

func (f *faultInjector) state() (ops int, fired bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ops, f.fired
}

// open abre la misma base (ya migrada) a través del driver con fallos.
func (f *faultInjector) open(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	probe, err := sql.Open("sqlite3", dsn)
	if err != nil {
		t.Fatal(err)
	}
	base := probe.Driver()
	_ = probe.Close()
	db := sql.OpenDB(faultConnector{dsn: dsn, base: base, f: f})
	t.Cleanup(func() { _ = db.Close() })
	return db
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

type faultConnector struct {
	dsn  string
	base driver.Driver
	f    *faultInjector
}

func (c faultConnector) Connect(context.Context) (driver.Conn, error) {
	conn, err := c.base.Open(c.dsn)
	if err != nil {
		return nil, err
	}
	return &faultConn{Conn: conn, f: c.f}, nil
}

func (c faultConnector) Driver() driver.Driver { return c.base }

// faultConn delega en la conexión real y consulta al inyector antes de
// cada operación.
type faultConn struct {
	driver.Conn
	f *faultInjector
}

func (c *faultConn) Prepare(q string) (driver.Stmt, error) {
	if err := c.f.check(); err != nil {
		return nil, err
	}
	return c.Conn.Prepare(q)
}

func (c *faultConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	if err := c.f.check(); err != nil {
		return nil, err
	}
	if p, ok := c.Conn.(driver.ConnPrepareContext); ok {
		return p.PrepareContext(ctx, q)
	}
	return c.Conn.Prepare(q)
}

func (c *faultConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if err := c.f.check(); err != nil {
		return nil, err
	}
	if b, ok := c.Conn.(driver.ConnBeginTx); ok {
		return b.BeginTx(ctx, opts)
	}
	return c.Conn.Begin() //nolint:staticcheck // respaldo del driver sin BeginTx.
}

func (c *faultConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	e, ok := c.Conn.(driver.ExecerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	if err := c.f.check(); err != nil {
		return nil, err
	}
	return e.ExecContext(ctx, q, args)
}

func (c *faultConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	qc, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	if err := c.f.check(); err != nil {
		return nil, err
	}
	return qc.QueryContext(ctx, q, args)
}

func (c *faultConn) CheckNamedValue(nv *driver.NamedValue) error {
	if v, ok := c.Conn.(driver.NamedValueChecker); ok {
		return v.CheckNamedValue(nv)
	}
	return driver.ErrSkip
}

func (c *faultConn) ResetSession(ctx context.Context) error {
	if r, ok := c.Conn.(driver.SessionResetter); ok {
		return r.ResetSession(ctx)
	}
	return nil
}

// --- Escenario -----------------------------------------------------------

// step es una petición del escenario y el estado que se espera sin fallos.
type step struct {
	name   string
	status int
	resp   resp
}

// scenarioRun recorre el escenario sin abortar: guarda cada respuesta para
// que el test decida qué es aceptable.
type scenarioRun struct {
	h     *harness
	s     session
	steps []step
}

func (r *scenarioRun) call(name, method, path string, body any, want int, out any) {
	res := r.h.do(req{method: method, path: path, body: body, headers: bearer(r.s.token)})
	r.record(name, want, res, out)
}

func (r *scenarioRun) upload(name, path, field, filename, ctype string, data []byte, fields map[string]string, want int, out any) {
	res := r.h.upload(r.s, path, field, filename, ctype, data, fields, nil)
	r.record(name, want, res, out)
}

func (r *scenarioRun) record(name string, want int, res resp, out any) {
	r.steps = append(r.steps, step{name: name, status: want, resp: res})
	if res.status == want && out != nil && len(res.body) > 0 {
		_ = json.Unmarshal(res.body, out)
	}
}

// faultScenario ejercita casi todos los casos de uso de colección.
func faultScenario(h *harness, s session, item, loc string) []step {
	r := &scenarioRun{h: h, s: s}
	var garage, drill, dup entityResp
	var tag, child, etype, tmpl, inv, notif, key, label, att, maint idName
	r.call("create location", http.MethodPost, "/api/v1/entities", map[string]any{"name": "Garaje", "entityTypeId": loc}, 201, &garage)
	r.call("create item", http.MethodPost, "/api/v1/entities", map[string]any{"name": "Taladro", "entityTypeId": item, "parentId": garage.ID}, 201, &drill)
	r.call("create tag", http.MethodPost, "/api/v1/tags", map[string]any{"name": "Herramientas"}, 201, &tag)
	r.call("create child tag", http.MethodPost, "/api/v1/tags", map[string]any{"name": "Eléctricas", "parentId": tag.ID}, 201, &child)
	r.call("update tag", http.MethodPut, "/api/v1/tags/"+child.ID, map[string]any{"name": "Eléctricas", "parentId": tag.ID, "color": "#ff0000"}, 200, nil)
	r.call("list tags", http.MethodGet, "/api/v1/tags", nil, 200, nil)
	r.call("get tag", http.MethodGet, "/api/v1/tags/"+tag.ID, nil, 200, nil)
	r.call("update item", http.MethodPut, "/api/v1/entities/"+drill.ID, map[string]any{
		"name": "Taladro", "entityTypeId": item, "parentId": garage.ID, "quantity": 2, "purchasePrice": 99,
		"purchaseDate": "2024-01-15", "tagIds": []string{child.ID},
		"fields": []map[string]any{{"name": "Voltaje", "type": "text", "textValue": "18V"}},
	}, 200, nil)
	r.call("patch item", http.MethodPatch, "/api/v1/entities/"+drill.ID, map[string]any{"quantity": 3}, 200, nil)
	r.call("get item", http.MethodGet, "/api/v1/entities/"+drill.ID, nil, 200, &drill)
	r.call("search", http.MethodGet, "/api/v1/entities?q=taladro&tags="+child.ID, nil, 200, nil)
	r.call("path", http.MethodGet, "/api/v1/entities/"+drill.ID+"/path", nil, 200, nil)
	r.call("tree", http.MethodGet, "/api/v1/entities/tree?withItems=true", nil, 200, nil)
	r.call("field names", http.MethodGet, "/api/v1/entities/fields", nil, 200, nil)
	r.call("field values", http.MethodGet, "/api/v1/entities/fields/values?field=Voltaje", nil, 200, nil)
	r.call("asset", http.MethodGet, "/api/v1/assets/"+drill.AssetID, nil, 200, nil)
	r.call("create maintenance", http.MethodPost, "/api/v1/entities/"+drill.ID+"/maintenance", map[string]any{"name": "Engrasar", "scheduledDate": "2027-01-01"}, 201, &maint)
	r.call("entity maintenance", http.MethodGet, "/api/v1/entities/"+drill.ID+"/maintenance", nil, 200, nil)
	r.call("update maintenance", http.MethodPut, "/api/v1/maintenance/"+maint.ID, map[string]any{"name": "Engrasar", "scheduledDate": "2027-01-01", "completedDate": "2027-01-02"}, 200, nil)
	r.call("duplicate", http.MethodPost, "/api/v1/entities/"+drill.ID+"/duplicate", map[string]any{"copyMaintenance": true, "copyCustomFields": true, "copyPrefix": "Copia "}, 201, &dup)
	r.call("list maintenance", http.MethodGet, "/api/v1/maintenance", nil, 200, nil)
	r.call("delete maintenance", http.MethodDelete, "/api/v1/maintenance/"+maint.ID, nil, 204, nil)
	r.upload("upload manual", "/api/v1/entities/"+drill.ID+"/attachments", "file", "manual.pdf", "application/pdf",
		[]byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n"), map[string]string{"type": "manual"}, 201, &att)
	r.call("update attachment", http.MethodPut, "/api/v1/entities/"+drill.ID+"/attachments/"+att.ID, map[string]any{"title": "Manual", "type": "manual"}, 200, nil)
	r.call("delete attachment", http.MethodDelete, "/api/v1/entities/"+drill.ID+"/attachments/"+att.ID, nil, 204, nil)
	r.call("create type", http.MethodPost, "/api/v1/entity-types", map[string]any{"name": "Vehículo", "icon": "mdi:car"}, 201, &etype)
	r.call("update type", http.MethodPut, "/api/v1/entity-types/"+etype.ID, map[string]any{"name": "Coche", "icon": "mdi:car"}, 200, nil)
	r.call("delete type", http.MethodDelete, "/api/v1/entity-types/"+etype.ID, nil, 204, nil)
	r.call("create template", http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Libro", "defaultName": "Libro", "defaultLocationId": garage.ID,
		"fields": []map[string]any{{"name": "ISBN", "type": "text"}},
	}, 201, &tmpl)
	r.call("update template", http.MethodPut, "/api/v1/templates/"+tmpl.ID, map[string]any{"name": "Libro", "defaultName": "Libro nuevo"}, 200, nil)
	r.call("template create-item", http.MethodPost, "/api/v1/templates/"+tmpl.ID+"/create-item", map[string]any{}, 201, nil)
	r.call("list templates", http.MethodGet, "/api/v1/templates", nil, 200, nil)
	r.call("delete template", http.MethodDelete, "/api/v1/templates/"+tmpl.ID, nil, 204, nil)
	r.call("get group", http.MethodGet, "/api/v1/groups", nil, 200, nil)
	r.call("update group", http.MethodPut, "/api/v1/groups", map[string]any{"name": "Casa", "currency": "EUR"}, 200, nil)
	r.call("members", http.MethodGet, "/api/v1/groups/members", nil, 200, nil)
	r.call("statistics", http.MethodGet, "/api/v1/groups/statistics", nil, 200, nil)
	r.call("stats locations", http.MethodGet, "/api/v1/groups/statistics/locations", nil, 200, nil)
	r.call("stats tags", http.MethodGet, "/api/v1/groups/statistics/tags", nil, 200, nil)
	r.call("stats price", http.MethodGet, "/api/v1/groups/statistics/purchase-price?start=2024-01-01&end=2024-12-31", nil, 200, nil)
	r.call("create invitation", http.MethodPost, "/api/v1/groups/invitations", map[string]any{"uses": 1, "expiresAt": time.Now().Add(time.Hour)}, 201, &inv)
	r.call("list invitations", http.MethodGet, "/api/v1/groups/invitations", nil, 200, nil)
	r.call("delete invitation", http.MethodDelete, "/api/v1/groups/invitations/"+inv.ID, nil, 204, nil)
	r.call("create notifier", http.MethodPost, "/api/v1/notifiers", map[string]any{"name": "ntfy", "url": "ntfy://ntfy.sh/topic"}, 201, &notif)
	r.call("update notifier", http.MethodPut, "/api/v1/notifiers/"+notif.ID, map[string]any{"name": "ntfy 2", "isActive": true}, 200, nil)
	r.call("list notifiers", http.MethodGet, "/api/v1/notifiers", nil, 200, nil)
	r.call("delete notifier", http.MethodDelete, "/api/v1/notifiers/"+notif.ID, nil, 204, nil)
	r.call("create api key", http.MethodPost, "/api/v1/users/self/api-keys", map[string]any{"name": "CI"}, 201, &key)
	r.call("list api keys", http.MethodGet, "/api/v1/users/self/api-keys", nil, 200, nil)
	r.call("delete api key", http.MethodDelete, "/api/v1/users/self/api-keys/"+key.ID, nil, 204, nil)
	r.call("self", http.MethodGet, "/api/v1/users/self", nil, 200, nil)
	r.call("update self", http.MethodPut, "/api/v1/users/self", map[string]any{"name": "Ana", "email": s.email}, 200, nil)
	r.call("create label", http.MethodPost, "/api/v1/label-templates", labelBody("Etiqueta", false), 201, &label)
	r.call("label preview", http.MethodGet, "/api/v1/label-templates/"+label.ID+"/preview?entityId="+drill.ID, nil, 200, nil)
	r.call("label render", http.MethodPost, "/api/v1/label-templates/"+label.ID+"/render", map[string]any{"entityIds": []string{drill.ID}, "format": "png"}, 200, nil)
	r.call("label render assets", http.MethodPost, "/api/v1/label-templates/"+label.ID+"/render-assets", map[string]any{"from": "000-001", "to": "000-005", "format": "pdf", "pageSize": "A4"}, 200, nil)
	r.call("label duplicate", http.MethodPost, "/api/v1/label-templates/"+label.ID+"/duplicate", nil, 201, nil)
	r.call("list labels", http.MethodGet, "/api/v1/label-templates", nil, 200, nil)
	r.call("quick label", http.MethodGet, "/api/v1/labelmaker/entity/"+drill.ID, nil, 200, nil)
	r.call("delete label", http.MethodDelete, "/api/v1/label-templates/"+label.ID, nil, 204, nil)
	r.call("export csv", http.MethodGet, "/api/v1/entities/export", nil, 200, nil)
	r.upload("import csv", "/api/v1/entities/import", "csv", "inv.csv", "text/csv", []byte(importCSV), nil, 200, nil)
	for _, a := range []string{"ensure-asset-ids", "ensure-import-refs", "zero-item-time-fields", "set-primary-photos", "create-missing-thumbnails"} {
		r.call("action "+a, http.MethodPost, "/api/v1/actions/"+a, nil, 200, nil)
	}
	r.call("delete duplicate", http.MethodDelete, "/api/v1/entities/"+dup.ID, nil, 204, nil)
	r.call("delete item", http.MethodDelete, "/api/v1/entities/"+drill.ID, nil, 204, nil)
	r.call("delete tag", http.MethodDelete, "/api/v1/tags/"+tag.ID, nil, 204, nil)
	return r.steps
}

func TestDatabaseFaultsSurfaceAsGeneric500(t *testing.T) {
	if testing.Short() {
		t.Skip("recorre el escenario una vez por cada operación SQL")
	}
	// Cada shard tiene su propia base y prueba las operaciones n ≡ k (mod P).
	shards := min(runtime.NumCPU(), 8)
	for k := range shards {
		t.Run(fmt.Sprintf("shard%d", k), func(t *testing.T) {
			t.Parallel()
			runFaultShard(t, k, shards)
		})
	}
}

func runFaultShard(t *testing.T, shard, shards int) {
	f := &faultInjector{}
	h := newHarness(t, func(o *options) { o.faults = f })
	s := h.newSession("ana@example.com")
	item, loc := h.types(s)

	// Línea base sin fallos: todas las respuestas son las esperadas.
	f.arm(0)
	for _, st := range faultScenario(h, s, item, loc) {
		if st.resp.status != st.status {
			t.Fatalf("baseline %s: %d, want %d: %s", st.name, st.resp.status, st.status, st.resp.body)
		}
	}
	total, _ := f.state()

	tried, absorbed := 0, 0
	// El margen cubre operaciones que crecen con los datos de cada vuelta.
	for n := shard + 1; n <= total+total/10; n += shards * faultStride {
		f.arm(n)
		steps := faultScenario(h, s, item, loc)
		_, fired := f.state()
		f.arm(0)
		if !fired {
			continue // el escenario terminó antes de la operación n
		}
		tried++
		// La primera respuesta distinta de la esperada debe ser el 500 genérico.
		for _, st := range steps {
			if bytes.Contains(st.resp.body, []byte("injected-db-fault")) || bytes.Contains(st.resp.body, []byte("secret_internal")) {
				t.Fatalf("fault %d: %s leaks the database error: %s", n, st.name, st.resp.body)
			}
			if st.resp.status == st.status {
				continue
			}
			if st.resp.status != http.StatusInternalServerError || !strings.Contains(string(st.resp.body), `"internal server error"`) {
				t.Errorf("fault %d: first deviation at %q is %d %s, want generic 500", n, st.name, st.resp.status, st.resp.body)
			}
			break
		}
		if !anyDeviation(steps) {
			// Fallo absorbido (auditoría, eventos, GC de blobs): aceptable
			// mientras la colección siga sana.
			absorbed++
		}
		// La colección sigue utilizable tras el fallo transitorio.
		if r := h.do(req{method: http.MethodGet, path: "/api/v1/entities", headers: bearer(s.token)}); r.status != http.StatusOK {
			t.Fatalf("fault %d: collection unusable afterwards: %d %s", n, r.status, r.body)
		}
	}
	if strings.Contains(f.log.String(), `"panic"`) {
		t.Fatalf("a database fault caused a panic:\n%s", f.log.String())
	}
	t.Logf("%d SQL operations in the scenario; %d faults injected, %d absorbed", total, tried, absorbed)
}

func anyDeviation(steps []step) bool {
	for _, st := range steps {
		if st.resp.status != st.status {
			return true
		}
	}
	return false
}

// authFaultScenario recorre los flujos de identidad con un usuario nuevo
// (seq lo hace único). El propietario owner invita al usuario nuevo.
func authFaultScenario(h *harness, owner session, seq int) []step {
	h.clock.Advance(10 * time.Minute) // vacía los limitadores de registro y login
	email := fmt.Sprintf("u%d@example.com", seq)
	r := &scenarioRun{h: h}
	anon := func(name, method, path string, body any, want int, out any) {
		res := h.do(req{method: method, path: path, body: body})
		r.record(name, want, res, out)
	}
	as := func(token string) func(name, method, path string, body any, want int, out any) {
		return func(name, method, path string, body any, want int, out any) {
			r.record(name, want, h.do(req{method: method, path: path, body: body, headers: bearer(token)}), out)
		}
	}
	var a, b, refreshed loginResult
	var inv struct {
		Token string `json:"token"`
	}
	anon("register", http.MethodPost, "/api/v1/users/register", map[string]any{"name": "U", "email": email, "password": password}, 204, nil)
	anon("login", http.MethodPost, "/api/v1/users/login", map[string]any{"username": email, "password": password, "stayLoggedIn": true}, 200, &a)
	anon("login 2", http.MethodPost, "/api/v1/users/login", map[string]any{"username": email, "password": password}, 200, &b)
	as(a.Token)("self", http.MethodGet, "/api/v1/users/self", nil, 200, nil)
	as(a.Token)("put settings", http.MethodPut, "/api/v1/users/self/settings", map[string]any{"theme": "glassdark"}, 204, nil)
	as(a.Token)("get settings", http.MethodGet, "/api/v1/users/self/settings", nil, 200, nil)
	// ADR-021: claves de IA por usuario (lectura y escritura del blob cifrado).
	as(a.Token)("put ai settings", http.MethodPut, "/api/v1/users/self/ai",
		map[string]any{"provider": "openai", "openaiKey": "fake-openai-key"}, 200, nil)
	as(a.Token)("get ai settings", http.MethodGet, "/api/v1/users/self/ai", nil, 200, nil)
	as(a.Token)("refresh", http.MethodGet, "/api/v1/users/refresh", nil, 200, &refreshed)
	as(refreshed.Token)("change password", http.MethodPut, "/api/v1/users/self/change-password", map[string]any{"current": password, "new": "brand new passphrase"}, 204, nil)
	as(owner.token)("invite", http.MethodPost, "/api/v1/groups/invitations", map[string]any{"uses": 1, "expiresAt": h.clock.Now().Add(time.Hour)}, 201, &inv)
	as(refreshed.Token)("accept invitation", http.MethodPost, "/api/v1/groups/invitations/"+inv.Token, nil, 200, nil)
	as(refreshed.Token)("groups all", http.MethodGet, "/api/v1/groups/all", nil, 200, nil)
	as(refreshed.Token)("logout", http.MethodPost, "/api/v1/users/logout", nil, 204, nil)
	h.mail.mu.Lock()
	h.mail.sent = nil
	h.mail.mu.Unlock()
	auditBefore := h.audit.count(out.AuditPasswordReset, out.OutcomeFailure)
	anon("forgot password", http.MethodPost, "/api/v1/users/forgot-password", map[string]any{"email": email}, 204, nil)
	token := ""
	h.mail.mu.Lock()
	if len(h.mail.sent) == 1 {
		text := h.mail.sent[0].Text
		if i := strings.Index(text, "token="); i >= 0 {
			token = strings.Fields(text[i+len("token="):])[0]
		}
	}
	h.mail.mu.Unlock()
	if token == "" {
		// forgot-password responde 204 aunque falle (sin enumeración), pero
		// el fallo debe quedar auditado. Sin correo, el escenario acaba aquí.
		if h.audit.count(out.AuditPasswordReset, out.OutcomeFailure) == auditBefore {
			r.steps = append(r.steps, step{name: "forgot password audit", status: -1,
				resp: resp{status: 0, body: []byte("swallowed reset failure was not audited")}})
		}
		return r.steps
	}
	anon("reset password", http.MethodPost, "/api/v1/users/reset-password", map[string]any{"token": token, "password": "after reset passphrase"}, 204, nil)
	var c loginResult
	anon("login after reset", http.MethodPost, "/api/v1/users/login", map[string]any{"username": email, "password": "after reset passphrase"}, 200, &c)
	as(c.Token)("logout all", http.MethodPost, "/api/v1/users/logout/all", nil, 204, nil)
	var d loginResult
	anon("login again", http.MethodPost, "/api/v1/users/login", map[string]any{"username": email, "password": "after reset passphrase"}, 200, &d)
	as(d.Token)("delete account", http.MethodDelete, "/api/v1/users/self", nil, 204, nil)
	_ = b
	return r.steps
}

func TestAuthFaultsSurfaceAsGeneric500(t *testing.T) {
	if testing.Short() {
		t.Skip("recorre el escenario una vez por cada operación SQL")
	}
	shards := min(runtime.NumCPU(), 8)
	for k := range shards {
		t.Run(fmt.Sprintf("shard%d", k), func(t *testing.T) {
			t.Parallel()
			f := &faultInjector{}
			h := newHarness(t, func(o *options) { o.faults = f })
			owner := h.newSession("owner@example.com")
			seq := 0
			next := func() []step { seq++; return authFaultScenario(h, owner, seq) }
			f.arm(0)
			for _, st := range next() {
				if st.resp.status != st.status {
					t.Fatalf("baseline %s: %d, want %d: %s", st.name, st.resp.status, st.status, st.resp.body)
				}
			}
			total, _ := f.state()
			tried := 0
			for n := k + 1; n <= total+total/10; n += shards * faultStride {
				f.arm(n)
				steps := next()
				_, fired := f.state()
				f.arm(0)
				if !fired {
					continue
				}
				tried++
				for _, st := range steps {
					if bytes.Contains(st.resp.body, []byte("injected-db-fault")) || bytes.Contains(st.resp.body, []byte("secret_internal")) {
						t.Fatalf("fault %d: %s leaks the database error: %s", n, st.name, st.resp.body)
					}
					if st.resp.status == st.status {
						continue
					}
					if st.resp.status != http.StatusInternalServerError || !strings.Contains(string(st.resp.body), `"internal server error"`) {
						t.Errorf("fault %d: first deviation at %q is %d %s, want generic 500", n, st.name, st.resp.status, st.resp.body)
					}
					break
				}
			}
			if strings.Contains(f.log.String(), `"panic"`) {
				t.Fatalf("a database fault caused a panic:\n%s", f.log.String())
			}
			t.Logf("%d SQL operations in the scenario; %d faults injected", total, tried)
		})
	}
}
