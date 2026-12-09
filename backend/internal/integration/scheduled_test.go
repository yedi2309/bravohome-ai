package integration

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/usecases"
)

// notifySpy sustituye al adaptador Shoutrrr: registra cada envío por URL.
type notifySpy struct {
	mu   sync.Mutex
	sent map[string][]string
	fail string // URL cuyo envío falla
}

func (n *notifySpy) Send(_ context.Context, url, msg string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if url == n.fail {
		return errors.New("delivery failed")
	}
	if n.sent == nil {
		n.sent = map[string][]string{}
	}
	n.sent[url] = append(n.sent[url], msg)
	return nil
}

// maintenanceWith construye el caso de uso del scheduler con otro sender.
func (h *harness) maintenanceWith(sender out.NotificationSender) *usecases.MaintenanceUseCase {
	h.t.Helper()
	d := *h.cdeps
	d.Notify = sender
	uc, err := usecases.NewMaintenanceUseCase(&d)
	if err != nil {
		h.t.Fatal(err)
	}
	return uc
}

func TestDailyMaintenanceNotifications(t *testing.T) {
	// Arrange: Ana tiene un mantenimiento para hoy y dos notifiers (uno
	// inactivo); Bob tiene un notifier pero nada pendiente.
	h := newHarness(t)
	ana, bob := h.newSession("ana@example.com"), h.newSession("bob@example.com")
	item, _ := h.types(ana)
	boiler := h.createEntity(ana, map[string]any{"name": "Caldera", "entityTypeId": item})
	today := time.Date(2027, 3, 15, 0, 0, 0, 0, time.UTC)
	h.call(ana, http.MethodPost, "/api/v1/entities/"+boiler.ID+"/maintenance", map[string]any{
		"name": "Revisión anual", "scheduledDate": today.Format("2006-01-02"),
	}, http.StatusCreated, nil)
	h.call(ana, http.MethodPost, "/api/v1/entities/"+boiler.ID+"/maintenance", map[string]any{
		"name": "Purgar radiadores", "scheduledDate": "2027-03-16",
	}, http.StatusCreated, nil)
	const anaURL, offURL, bobURL = "ntfy://ntfy.sh/ana", "ntfy://ntfy.sh/off", "ntfy://ntfy.sh/bob"
	h.call(ana, http.MethodPost, "/api/v1/notifiers", map[string]any{"name": "móvil", "url": anaURL}, http.StatusCreated, nil)
	h.call(ana, http.MethodPost, "/api/v1/notifiers", map[string]any{"name": "apagado", "url": offURL, "isActive": false}, http.StatusCreated, nil)
	h.call(bob, http.MethodPost, "/api/v1/notifiers", map[string]any{"name": "bob", "url": bobURL}, http.StatusCreated, nil)
	spy := &notifySpy{}
	uc := h.maintenanceWith(spy)
	ctx := context.Background()

	// Act + Assert: fuera de las 08:00 no se envía nada.
	if n, err := uc.SendDueNotifications(ctx, today.Add(7*time.Hour)); n != 0 || err != nil {
		t.Fatalf("07:00 must be a no-op: %d %v", n, err)
	}
	n, err := uc.SendDueNotifications(ctx, today.Add(8*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("08:00: sent=%d err=%v", n, err)
	}
	msgs := spy.sent[anaURL]
	if len(msgs) != 1 || !strings.Contains(msgs[0], "Revisión anual") || !strings.Contains(msgs[0], "Caldera") {
		t.Fatalf("unexpected message: %v", msgs)
	}
	if len(spy.sent[offURL]) != 0 || len(spy.sent[bobURL]) != 0 {
		t.Fatalf("inactive or foreign notifiers must not be used: %v", spy.sent)
	}

	// Un notifier que falla devuelve error sin detener los demás envíos.
	h.call(ana, http.MethodPost, "/api/v1/notifiers", map[string]any{"name": "roto", "url": "ntfy://ntfy.sh/broken"}, http.StatusCreated, nil)
	spy2 := &notifySpy{fail: "ntfy://ntfy.sh/broken"}
	n, err = h.maintenanceWith(spy2).SendDueNotifications(ctx, today.Add(8*time.Hour))
	if err == nil || n != 1 || len(spy2.sent[anaURL]) != 1 {
		t.Fatalf("partial failure: sent=%d err=%v", n, err)
	}

	// Sin sender configurado la función no está disponible.
	if _, err := h.maintenanceWith(nil).SendDueNotifications(ctx, today.Add(8*time.Hour)); !errors.Is(err, usecases.ErrFeatureUnavailable) {
		t.Fatalf("nil sender: %v", err)
	}
}

func TestHousekeepingPurges(t *testing.T) {
	// Arrange: una sesión, un token de restablecimiento y una invitación.
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	h.call(ana, http.MethodPost, "/api/v1/groups/invitations", map[string]any{
		"uses": 1, "expiresAt": time.Now().Add(time.Hour),
	}, http.StatusCreated, nil)
	if r := h.do(req{method: http.MethodPost, path: "/api/v1/users/forgot-password", body: map[string]any{"email": ana.email}}); r.status != http.StatusNoContent {
		t.Fatalf("forgot: %d", r.status)
	}
	hk, err := usecases.NewHousekeepingUseCase(h.repos.Tokens, h.repos.Invitations, h.cdeps, h.transfer, usecases.CollectionOptions{AutoIncrementAssetID: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	now := time.Now() // hora local, como el scheduler

	// Act + Assert: hoy nada ha caducado.
	for name, purge := range map[string]func(context.Context, time.Time) (int, error){
		"tokens": hk.PurgeExpiredTokens, "resets": hk.PurgeExpiredResets, "invitations": hk.PurgeExpiredInvitations,
	} {
		if n, err := purge(ctx, now); err != nil || n != 0 {
			t.Fatalf("%s purged too early: %d %v", name, n, err)
		}
	}
	// Dentro de un año todo ha caducado y se borra.
	later := now.AddDate(1, 0, 0)
	for name, purge := range map[string]func(context.Context, time.Time) (int, error){
		"tokens": hk.PurgeExpiredTokens, "resets": hk.PurgeExpiredResets, "invitations": hk.PurgeExpiredInvitations,
	} {
		if n, err := purge(ctx, later); err != nil || n < 1 {
			t.Fatalf("%s not purged: %d %v", name, n, err)
		}
	}
	if r, _ := h.self(ana.token); r.status != http.StatusUnauthorized {
		t.Fatalf("purged session still valid: %d", r.status)
	}
	// Con auto-incremento activo y todas las entidades numeradas no hay nada que rellenar.
	if n, err := hk.EnsureAllAssetIDs(ctx); err != nil || n != 0 {
		t.Fatalf("EnsureAllAssetIDs: %d %v", n, err)
	}
	off, _ := usecases.NewHousekeepingUseCase(h.repos.Tokens, h.repos.Invitations, h.cdeps, h.transfer, usecases.CollectionOptions{})
	if n, err := off.EnsureAllAssetIDs(ctx); err != nil || n != 0 {
		t.Fatalf("disabled EnsureAllAssetIDs: %d %v", n, err)
	}
}

func TestOfflineResetLinkForCLI(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	old := h.login("ana@example.com", false)
	ctx := context.Background()

	link, err := h.auth.IssueResetLink(ctx, "ana@example.com")
	if err != nil || !strings.HasPrefix(link, "https://bravohome.example/reset-password?token=") {
		t.Fatalf("link=%q err=%v", link, err)
	}
	if _, err := h.auth.IssueResetLink(ctx, "nadie@example.com"); err == nil {
		t.Fatal("unknown email must fail for the CLI")
	}
	if _, err := h.auth.IssueResetLink(ctx, "not-an-email"); err == nil {
		t.Fatal("invalid email must fail")
	}
	token := link[strings.Index(link, "token=")+len("token="):]
	r := h.do(req{method: http.MethodPost, path: "/api/v1/users/reset-password", body: map[string]any{"token": token, "password": "a fresh cli passphrase"}})
	if r.status != http.StatusNoContent {
		t.Fatalf("reset with CLI link: %d %s", r.status, r.body)
	}
	if r, _ := h.self(old.Token); r.status != http.StatusUnauthorized {
		t.Fatal("CLI reset must revoke sessions")
	}
}

func TestCollectionReadEndpoints(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")

	// GET /groups devuelve la colección actual.
	var g struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	h.call(ana, http.MethodGet, "/api/v1/groups", nil, http.StatusOK, &g)
	if g.ID != ana.group {
		t.Fatalf("group: %+v", g)
	}

	// Invitaciones: listar y revocar.
	var inv struct {
		ID string `json:"id"`
	}
	h.call(ana, http.MethodPost, "/api/v1/groups/invitations", map[string]any{"uses": 2, "expiresAt": time.Now().Add(time.Hour)}, http.StatusCreated, &inv)
	var invs []struct {
		ID string `json:"id"`
	}
	h.call(ana, http.MethodGet, "/api/v1/groups/invitations", nil, http.StatusOK, &invs)
	if len(invs) != 1 || invs[0].ID != inv.ID {
		t.Fatalf("invitations: %+v", invs)
	}
	h.call(ana, http.MethodDelete, "/api/v1/groups/invitations/"+inv.ID, nil, http.StatusNoContent, nil)
	h.call(ana, http.MethodGet, "/api/v1/groups/invitations", nil, http.StatusOK, &invs)
	if len(invs) != 0 {
		t.Fatal("revoked invitation still listed")
	}
	h.call(ana, http.MethodDelete, "/api/v1/groups/invitations/"+inv.ID, nil, http.StatusNotFound, nil)

	// Etiquetas: el bootstrap crea 6.
	var tags []idName
	h.call(ana, http.MethodGet, "/api/v1/tags", nil, http.StatusOK, &tags)
	if len(tags) != 6 {
		t.Fatalf("bootstrap tags: %d", len(tags))
	}

	// API keys: crear (auditado), listar sin secreto y revocar.
	var key struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	h.call(ana, http.MethodPost, "/api/v1/users/self/api-keys", map[string]any{"name": "CI"}, http.StatusCreated, &key)
	if h.audit.count(out.AuditAPIKeyCreate, out.OutcomeSuccess) != 1 {
		t.Fatal("expected apikey.create audit event")
	}
	r := h.call(ana, http.MethodGet, "/api/v1/users/self/api-keys", nil, http.StatusOK, nil)
	if !strings.Contains(string(r.body), key.ID) || strings.Contains(string(r.body), key.Token) {
		t.Fatalf("api key list must show the id and never the secret: %s", r.body)
	}
}

func TestEntityDuplicate(t *testing.T) {
	h := newHarness(t)
	ana := h.newSession("ana@example.com")
	item, _ := h.types(ana)
	src := h.createEntity(ana, map[string]any{"name": "Taladro", "entityTypeId": item})
	// Los campos personalizados se fijan al editar (el alta no los admite).
	h.call(ana, http.MethodPut, "/api/v1/entities/"+src.ID, map[string]any{
		"name": "Taladro", "entityTypeId": item, "purchasePrice": 120, "tagIds": []string{},
		"fields": []map[string]any{{"name": "Voltaje", "type": "text", "textValue": "18V"}},
	}, http.StatusOK, &src)
	h.call(ana, http.MethodPost, "/api/v1/entities/"+src.ID+"/maintenance", map[string]any{
		"name": "Engrasar", "scheduledDate": "2027-01-01",
	}, http.StatusCreated, nil)

	var full, bare entityResp
	h.call(ana, http.MethodPost, "/api/v1/entities/"+src.ID+"/duplicate", map[string]any{
		"copyMaintenance": true, "copyCustomFields": true, "copyPrefix": "Copia de ",
	}, http.StatusCreated, &full)
	h.call(ana, http.MethodPost, "/api/v1/entities/"+src.ID+"/duplicate", map[string]any{}, http.StatusCreated, &bare)

	if full.ID == src.ID || full.Name != "Copia de Taladro" || full.AssetID == src.AssetID || full.AssetID == "" {
		t.Fatalf("duplicate: %+v (src %+v)", full, src)
	}
	if len(full.Fields) != 1 || len(bare.Fields) != 0 {
		t.Fatalf("custom fields: full=%d bare=%d", len(full.Fields), len(bare.Fields))
	}
	var ms []any
	h.call(ana, http.MethodGet, "/api/v1/entities/"+full.ID+"/maintenance", nil, http.StatusOK, &ms)
	if len(ms) != 1 {
		t.Fatalf("maintenance copied: %d", len(ms))
	}
	h.call(ana, http.MethodGet, "/api/v1/entities/"+bare.ID+"/maintenance", nil, http.StatusOK, &ms)
	if len(ms) != 0 {
		t.Fatalf("maintenance must not be copied: %d", len(ms))
	}
	// Duplicar una entidad ajena o inexistente: 404.
	bob := h.newSession("bob@example.com")
	h.call(bob, http.MethodPost, "/api/v1/entities/"+src.ID+"/duplicate", map[string]any{}, http.StatusNotFound, nil)
}

func TestForgotPasswordFailuresAreAudited(t *testing.T) {
	// Arrange: el SMTP falla.
	h := newHarness(t)
	h.register("ana@example.com")
	h.mail.err = errors.New("smtp down")

	// Act: la respuesta no cambia (sin enumeración)...
	r := h.do(req{method: http.MethodPost, path: "/api/v1/users/forgot-password", body: map[string]any{"email": "ana@example.com"}})

	// Assert: ...pero el fallo queda auditado sin datos personales.
	if r.status != http.StatusNoContent {
		t.Fatalf("forgot: %d", r.status)
	}
	if h.audit.count(out.AuditPasswordReset, out.OutcomeFailure) != 1 {
		t.Fatal("mail failure must be audited")
	}
	h.audit.mu.Lock()
	defer h.audit.mu.Unlock()
	for _, rec := range h.audit.records {
		for k, v := range rec.Detail {
			if strings.Contains(v, "ana@example.com") {
				t.Fatalf("audit detail %q leaks the email", k)
			}
		}
	}
}
