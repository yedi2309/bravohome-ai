package integration

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/mid"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// HU-01 / RF-01: registro con colección personal inicializada.
func TestRegisterCreatesBootstrappedCollection(t *testing.T) {
	h := newHarness(t)

	h.register("ana@example.com")

	ctx := context.Background()
	u, err := h.repos.Users.FindByEmail(ctx, vo.MustEmail("ana@example.com"))
	if err != nil || u.DefaultGroupID == nil || !u.IsSuperuser {
		t.Fatalf("user = %+v err=%v", u, err)
	}
	tenant := vo.MustTenantID(*u.DefaultGroupID)
	m, err := h.repos.Groups.Membership(ctx, tenant, u.ID)
	if err != nil || !m.IsOwner() {
		t.Fatalf("membership = %+v err=%v", m, err)
	}
	types, _ := h.repos.EntityTypes.List(ctx, tenant)
	tags, _ := h.repos.Tags.List(ctx, tenant)
	tree, _ := h.repos.Entities.Tree(ctx, tenant, false)
	if len(types) != 2 || len(tags) != 6 || len(tree) != 8 {
		t.Fatalf("bootstrap: types=%d tags=%d locations=%d", len(types), len(tags), len(tree))
	}
	if strings.Contains(u.PasswordHash, password) || !strings.HasPrefix(u.PasswordHash, "$argon2id$") {
		t.Fatal("password must be stored as Argon2id")
	}
}

func TestRegisterValidationAndConflict(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")

	short := h.do(req{method: http.MethodPost, path: "/api/v1/users/register", body: map[string]any{
		"name": "Bob", "email": "bob@example.com", "password": "short",
	}})
	dup := h.do(req{method: http.MethodPost, path: "/api/v1/users/register", body: map[string]any{
		"name": "Otra", "email": "ANA@example.com", "password": password,
	}})
	unknownField := h.do(req{method: http.MethodPost, path: "/api/v1/users/register", body: map[string]any{
		"name": "Eve", "email": "eve@example.com", "password": password, "isSuperuser": true,
	}})

	if short.status != http.StatusBadRequest || errorFields(t, short)["password"] == "" {
		t.Fatalf("short password: %d %s", short.status, short.body)
	}
	if dup.status != http.StatusConflict || contains(string(dup.body), "ana@") {
		t.Fatalf("duplicate: %d %s", dup.status, dup.body)
	}
	// OWASP API3 (mass assignment): un campo desconocido se rechaza.
	if unknownField.status != http.StatusBadRequest || errorFields(t, unknownField)["isSuperuser"] == "" {
		t.Fatalf("unknown field: %d %s", unknownField.status, unknownField.body)
	}
}

func TestRegistrationDisabledRequiresInvitation(t *testing.T) {
	h := newHarness(t, func(o *options) { o.allowRegistration = false })

	r := h.do(req{method: http.MethodPost, path: "/api/v1/users/register", body: map[string]any{
		"name": "Ana", "email": "ana@example.com", "password": password,
	}})

	if r.status != http.StatusForbidden {
		t.Fatalf("status = %d", r.status)
	}
}

// HU-01: registro con invitación (rol user, usos decrementados).
func TestRegisterWithInvitation(t *testing.T) {
	h := newHarness(t, func(o *options) { o.allowRegistration = false })
	ctx := context.Background()
	owner := identity.User{ID: vo.NewID(), Name: "Owner", Email: vo.MustEmail("owner@example.com"), PasswordHash: "x"}
	if _, err := h.repos.Users.Create(ctx, owner); err != nil {
		t.Fatal(err)
	}
	g, err := h.repos.Groups.Create(ctx, identity.Group{ID: vo.NewID(), Name: "Casa", Currency: "EUR"}, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	token := "invitation-token-0123456789abcdef"
	sum := sha256.Sum256([]byte(token))
	inv := identity.Invitation{ID: vo.NewID(), GroupID: g.Tenant(), TokenHash: sum[:], ExpiresAt: h.clock.Now().Add(time.Hour), Uses: 2}
	if err := h.repos.Invitations.Create(ctx, inv); err != nil {
		t.Fatal(err)
	}

	r := h.do(req{method: http.MethodPost, path: "/api/v1/users/register", body: map[string]any{
		"token": token, "name": "Ana", "email": "ana@example.com", "password": password,
	}})
	bad := h.do(req{method: http.MethodPost, path: "/api/v1/users/register", body: map[string]any{
		"token": "wrong-token-0123456789", "name": "Bob", "email": "bob@example.com", "password": password,
	}})

	if r.status != http.StatusNoContent {
		t.Fatalf("register: %d %s", r.status, r.body)
	}
	m, err := h.repos.Groups.Membership(ctx, g.Tenant(), mustUser(t, h, "ana@example.com"))
	if err != nil || m.Role != vo.RoleUser {
		t.Fatalf("membership = %+v err=%v", m, err)
	}
	invs, _ := h.repos.Invitations.List(ctx, g.Tenant())
	if len(invs) != 1 || invs[0].Uses != 1 {
		t.Fatalf("invitation uses = %+v", invs)
	}
	if bad.status != http.StatusBadRequest || errorFields(t, bad)["token"] == "" {
		t.Fatalf("bad token: %d %s", bad.status, bad.body)
	}
}

// HU-02 / RF-02: login con cookies HttpOnly y token guardado como SHA-256.
func TestLoginSetsCookiesAndStoresHashedToken(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")

	lr := h.login("ana@example.com", true)

	if lr.Token == "" || lr.AttachmentToken == "" || lr.Token == lr.AttachmentToken {
		t.Fatalf("tokens = %+v", lr)
	}
	if d := lr.ExpiresAt.Sub(h.clock.Now()); d < 27*24*time.Hour || d > 29*24*time.Hour {
		t.Fatalf("stay logged in should last 28 days, got %v", d)
	}
	tok := cookieNamed(lr.cookies, mid.CookieToken)
	if tok == nil || !tok.HttpOnly || tok.SameSite != http.SameSiteLaxMode || tok.Value != lr.Token {
		t.Fatalf("bh.auth.token cookie = %+v", tok)
	}
	for _, name := range []string{mid.CookieRemember, mid.CookieSession, mid.CookieAttachmentToken} {
		if cookieNamed(lr.cookies, name) == nil {
			t.Fatalf("missing cookie %s", name)
		}
	}
	ctx := context.Background()
	sum := sha256.Sum256([]byte(lr.Token))
	if _, err := h.repos.Tokens.FindSessionByHash(ctx, sum[:]); err != nil {
		t.Fatalf("token must be stored as SHA-256: %v", err)
	}
	if _, err := h.repos.Tokens.FindSessionByHash(ctx, []byte(lr.Token)); err == nil {
		t.Fatal("plain token must not be stored")
	}
	if h.audit.count(out.AuditLoginSuccess, out.OutcomeSuccess) != 1 {
		t.Fatal("expected auth.login.success")
	}
}

func TestSessionByCookieAndBearer(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	lr := h.login("ana@example.com", false)

	viaBearer, profile := h.self(lr.Token)
	viaCookie := h.do(req{method: http.MethodGet, path: "/api/v1/users/self", cookies: lr.cookies})
	cookieWithoutRemember := h.do(req{method: http.MethodGet, path: "/api/v1/users/self", cookies: []*http.Cookie{cookieNamed(lr.cookies, mid.CookieToken)}})
	anonymous := h.do(req{method: http.MethodGet, path: "/api/v1/users/self"})

	if viaBearer.status != http.StatusOK || profile["email"] != "ana@example.com" || len(profile["groupIds"].([]any)) != 1 {
		t.Fatalf("bearer: %d %v", viaBearer.status, profile)
	}
	if _, leaked := profile["password"]; leaked {
		t.Fatal("password hash must never be returned")
	}
	if viaCookie.status != http.StatusOK {
		t.Fatalf("cookie: %d %s", viaCookie.status, viaCookie.body)
	}
	if cookieWithoutRemember.status != http.StatusUnauthorized || anonymous.status != http.StatusUnauthorized {
		t.Fatalf("cookie without remember=%d anonymous=%d", cookieWithoutRemember.status, anonymous.status)
	}
	if !contains(string(anonymous.body), `"error":"unauthorized"`) {
		t.Fatalf("uniform error body expected: %s", anonymous.body)
	}
}

// HU-02: sin enumeración de cuentas (mismo 401 e igualación temporal).
func TestLoginDoesNotEnumerateAccounts(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")

	unknown := h.do(req{method: http.MethodPost, path: "/api/v1/users/login", body: map[string]any{
		"username": "nadie@example.com", "password": password,
	}})
	wrong := h.do(req{method: http.MethodPost, path: "/api/v1/users/login", body: map[string]any{
		"username": "ana@example.com", "password": "wrong password here",
	}})

	if unknown.status != http.StatusUnauthorized || wrong.status != http.StatusUnauthorized || string(unknown.body) != string(wrong.body) {
		t.Fatalf("unknown=%d %s wrong=%d %s", unknown.status, unknown.body, wrong.status, wrong.body)
	}
	if h.hasher.dummy != 1 {
		t.Fatalf("unknown account must run a dummy Argon2id verification, got %d", h.hasher.dummy)
	}
	if h.audit.count(out.AuditLoginFailure, out.OutcomeFailure) != 2 {
		t.Fatal("expected two auth.login.failure events")
	}
}

// Gate Fase 3: brute force devuelve 429 con Retry-After y backoff exponencial.
func TestBruteForceIsRateLimited(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	attempt := func() resp {
		return h.do(req{method: http.MethodPost, path: "/api/v1/users/login", body: map[string]any{
			"username": "ana@example.com", "password": "not the password",
		}})
	}

	for i := range 5 {
		if r := attempt(); r.status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i+1, r.status)
		}
	}
	blocked := attempt()

	if blocked.status != http.StatusTooManyRequests || blocked.header.Get("Retry-After") != "10" {
		t.Fatalf("expected 429 with Retry-After 10, got %d %q", blocked.status, blocked.header.Get("Retry-After"))
	}
	if h.audit.count(out.AuditLoginFailure, "") != 5 {
		t.Fatalf("expected 5 audited failures, got %d", h.audit.count(out.AuditLoginFailure, ""))
	}
	// Tras el backoff se permite de nuevo; otro bloqueo dobla la espera.
	h.clock.Advance(11 * time.Second)
	for range 5 {
		attempt()
	}
	second := attempt()
	if second.status != http.StatusTooManyRequests || second.header.Get("Retry-After") != "20" {
		t.Fatalf("expected exponential backoff 20s, got %d %q", second.status, second.header.Get("Retry-After"))
	}
	// Un login correcto desde otra ruta no se ve afectado.
	if r := h.do(req{method: http.MethodPost, path: "/api/v1/users/forgot-password", body: map[string]any{"email": "x@example.com"}}); r.status != http.StatusNoContent {
		t.Fatalf("forgot-password should not share the login bucket: %d", r.status)
	}
}

func TestRegisterLimiter(t *testing.T) {
	h := newHarness(t)
	var last resp
	for i := range 6 {
		last = h.do(req{method: http.MethodPost, path: "/api/v1/users/register", body: map[string]any{
			"name": "U", "email": "u" + string(rune('a'+i)) + "@example.com", "password": password,
		}})
	}
	if last.status != http.StatusTooManyRequests || last.header.Get("Retry-After") == "" {
		t.Fatalf("sixth registration: %d", last.status)
	}
}

// Gate Fase 3: las API keys solo se aceptan en Authorization: Bearer.
func TestAPIKeyOnlyAcceptedAsBearer(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	lr := h.login("ana@example.com", false)
	created := h.do(req{method: http.MethodPost, path: "/api/v1/users/self/api-keys", headers: bearer(lr.Token), body: map[string]any{"name": "CI"}})
	if created.status != http.StatusCreated {
		t.Fatalf("create api key: %d %s", created.status, created.body)
	}
	var key struct {
		ID, Token string
		ExpiresAt time.Time
	}
	created.json(t, &key)
	if !strings.HasPrefix(key.Token, "bh_") || key.ExpiresAt.Sub(h.clock.Now()) < 29*24*time.Hour {
		t.Fatalf("key = %+v", key)
	}

	viaBearer, _ := h.self(key.Token)
	viaCookie := h.do(req{method: http.MethodGet, path: "/api/v1/users/self", cookies: []*http.Cookie{
		{Name: mid.CookieToken, Value: key.Token}, {Name: mid.CookieRemember, Value: "true"},
	}})
	viaQuery := h.do(req{method: http.MethodGet, path: "/api/v1/users/self?access_token=" + url.QueryEscape(key.Token)})
	viaWS := h.do(req{method: http.MethodGet, path: "/api/v1/users/self", headers: map[string]string{"Sec-WebSocket-Protocol": "bh-auth, " + key.Token}})

	if viaBearer.status != http.StatusOK {
		t.Fatalf("bearer api key: %d", viaBearer.status)
	}
	for name, r := range map[string]resp{"cookie": viaCookie, "query": viaQuery, "websocket": viaWS} {
		if r.status != http.StatusUnauthorized {
			t.Errorf("api key via %s must be rejected, got %d", name, r.status)
		}
	}

	// Una API key no puede crear otras ni hacer logout; revocada deja de valer.
	if r := h.do(req{method: http.MethodPost, path: "/api/v1/users/self/api-keys", headers: bearer(key.Token), body: map[string]any{"name": "x"}}); r.status != http.StatusForbidden {
		t.Fatalf("api key minting api key: %d", r.status)
	}
	if r := h.do(req{method: http.MethodPost, path: "/api/v1/users/logout", headers: bearer(key.Token)}); r.status != http.StatusBadRequest {
		t.Fatalf("logout with api key: %d", r.status)
	}
	if r := h.do(req{method: http.MethodDelete, path: "/api/v1/users/self/api-keys/" + key.ID, headers: bearer(lr.Token)}); r.status != http.StatusNoContent {
		t.Fatalf("revoke: %d", r.status)
	}
	if r, _ := h.self(key.Token); r.status != http.StatusUnauthorized {
		t.Fatalf("revoked key still valid: %d", r.status)
	}
	if h.audit.count(out.AuditAPIKeyCreate, "") != 1 || h.audit.count(out.AuditAPIKeyRevoke, "") != 1 {
		t.Fatal("expected apikey.create and apikey.revoke audit events")
	}
}

// ?access_token solo admite tokens de rol attachments, y estos no sirven en
// rutas userMW.
func TestQueryTokenRestrictedToAttachments(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	lr := h.login("ana@example.com", false)

	sessionInQuery := h.do(req{method: http.MethodGet, path: "/api/v1/users/self?access_token=" + lr.Token})
	attachmentsAsBearer, _ := h.self(lr.AttachmentToken)

	if sessionInQuery.status != http.StatusUnauthorized {
		t.Fatalf("user session in query: %d", sessionInQuery.status)
	}
	if attachmentsAsBearer.status != http.StatusForbidden {
		t.Fatalf("attachments token on userMW route: %d", attachmentsAsBearer.status)
	}
}

// HU-03: suplantación de colección -> 403 + tenant.access.denied.
func TestTenantSpoofingIsDenied(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	h.register("eve@example.com")
	ana := h.login("ana@example.com", false)
	eve, _ := h.repos.Users.FindByEmail(context.Background(), vo.MustEmail("eve@example.com"))

	spoof := h.do(req{method: http.MethodGet, path: "/api/v1/users/self", headers: map[string]string{
		"Authorization": "Bearer " + ana.Token, "X-Tenant": eve.DefaultGroupID.String(),
	}})
	spoofQuery := h.do(req{method: http.MethodGet, path: "/api/v1/users/self?tenant=" + eve.DefaultGroupID.String(), headers: bearer(ana.Token)})
	invalid := h.do(req{method: http.MethodGet, path: "/api/v1/users/self", headers: map[string]string{
		"Authorization": "Bearer " + ana.Token, "X-Tenant": "not-a-uuid",
	}})

	if spoof.status != http.StatusForbidden || spoofQuery.status != http.StatusForbidden {
		t.Fatalf("spoof header=%d query=%d", spoof.status, spoofQuery.status)
	}
	if h.audit.count(out.AuditTenantDenied, out.OutcomeDenied) != 2 {
		t.Fatal("expected tenant.access.denied audit events")
	}
	if invalid.status != http.StatusBadRequest {
		t.Fatalf("invalid tenant: %d", invalid.status)
	}
}

func TestLogoutRefreshAndLogoutAll(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	a := h.login("ana@example.com", true)
	b := h.login("ana@example.com", false)

	refreshed := h.do(req{method: http.MethodGet, path: "/api/v1/users/refresh", headers: bearer(a.Token)})
	var nt loginResult
	refreshed.json(t, &nt)
	if refreshed.status != http.StatusOK || nt.Token == a.Token || nt.ExpiresAt.Sub(h.clock.Now()) < 27*24*time.Hour {
		t.Fatalf("refresh: %d %+v", refreshed.status, nt)
	}
	if r, _ := h.self(a.Token); r.status != http.StatusUnauthorized {
		t.Fatal("old token must be revoked after refresh")
	}

	if r := h.do(req{method: http.MethodPost, path: "/api/v1/users/logout", headers: bearer(nt.Token)}); r.status != http.StatusNoContent {
		t.Fatalf("logout: %d", r.status)
	}
	if r, _ := h.self(nt.Token); r.status != http.StatusUnauthorized {
		t.Fatal("token must be revoked after logout")
	}
	if r, _ := h.self(b.Token); r.status != http.StatusOK {
		t.Fatal("other session must survive a single logout")
	}

	c := h.login("ana@example.com", false)
	if r := h.do(req{method: http.MethodPost, path: "/api/v1/users/logout/all", headers: bearer(c.Token)}); r.status != http.StatusNoContent {
		t.Fatalf("logout/all: %d", r.status)
	}
	for _, tok := range []string{b.Token, c.Token} {
		if r, _ := h.self(tok); r.status != http.StatusUnauthorized {
			t.Fatal("all sessions must be revoked")
		}
	}
}

// RF-04: recuperación sin enumeración; el reset revoca todas las sesiones.
func TestForgotAndResetPassword(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	old := h.login("ana@example.com", false)

	unknown := h.do(req{method: http.MethodPost, path: "/api/v1/users/forgot-password", body: map[string]any{"email": "nadie@example.com"}})
	known := h.do(req{method: http.MethodPost, path: "/api/v1/users/forgot-password", body: map[string]any{"email": "ana@example.com"}})

	if unknown.status != http.StatusNoContent || known.status != http.StatusNoContent || len(h.mail.sent) != 1 {
		t.Fatalf("forgot: unknown=%d known=%d mails=%d", unknown.status, known.status, len(h.mail.sent))
	}
	text := h.mail.sent[0].Text
	i := strings.Index(text, "https://bravohome.example/reset-password?token=")
	if i < 0 {
		t.Fatalf("reset link missing: %s", text)
	}
	link, _ := url.Parse(strings.Fields(text[i:])[0])
	token := link.Query().Get("token")

	newPass := "a brand new passphrase"
	reset := h.do(req{method: http.MethodPost, path: "/api/v1/users/reset-password", body: map[string]any{"token": token, "password": newPass}})
	reuse := h.do(req{method: http.MethodPost, path: "/api/v1/users/reset-password", body: map[string]any{"token": token, "password": "another passphrase!"}})

	if reset.status != http.StatusNoContent {
		t.Fatalf("reset: %d %s", reset.status, reset.body)
	}
	if reuse.status != http.StatusBadRequest {
		t.Fatalf("token reuse: %d", reuse.status)
	}
	if r, _ := h.self(old.Token); r.status != http.StatusUnauthorized {
		t.Fatal("reset must revoke all sessions")
	}
	if r := h.do(req{method: http.MethodPost, path: "/api/v1/users/login", body: map[string]any{"username": "ana@example.com", "password": newPass}}); r.status != http.StatusOK {
		t.Fatalf("login with new password: %d", r.status)
	}
	if h.audit.count(out.AuditPasswordReset, out.OutcomeSuccess) != 1 {
		t.Fatal("expected auth.password.reset")
	}
	// Caducado tras 1 h.
	h.do(req{method: http.MethodPost, path: "/api/v1/users/forgot-password", body: map[string]any{"email": "ana@example.com"}})
	h.clock.Advance(61 * time.Minute)
	text = h.mail.sent[1].Text
	link, _ = url.Parse(strings.Fields(text[strings.Index(text, "https://"):])[0])
	if r := h.do(req{method: http.MethodPost, path: "/api/v1/users/reset-password", body: map[string]any{"token": link.Query().Get("token"), "password": newPass + "!"}}); r.status != http.StatusBadRequest {
		t.Fatalf("expired token: %d", r.status)
	}
}

func TestDemoModeBlocksDestructiveAccountActions(t *testing.T) {
	h := newHarness(t, func(o *options) { o.demo = true })
	h.register("demo@example.com")
	lr := h.login("demo@example.com", false)

	forgot := h.do(req{method: http.MethodPost, path: "/api/v1/users/forgot-password", body: map[string]any{"email": "demo@example.com"}})
	del := h.do(req{method: http.MethodDelete, path: "/api/v1/users/self", headers: bearer(lr.Token)})

	if forgot.status != http.StatusForbidden || del.status != http.StatusForbidden {
		t.Fatalf("forgot=%d delete=%d", forgot.status, del.status)
	}
}

func TestChangePasswordKeepsCurrentSessionOnly(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	current := h.login("ana@example.com", false)
	other := h.login("ana@example.com", false)

	wrong := h.do(req{method: http.MethodPut, path: "/api/v1/users/self/change-password", headers: bearer(current.Token), body: map[string]any{"current": "nope nope nope", "new": "brand new passphrase"}})
	ok := h.do(req{method: http.MethodPut, path: "/api/v1/users/self/change-password", headers: bearer(current.Token), body: map[string]any{"current": password, "new": "brand new passphrase"}})

	if wrong.status != http.StatusBadRequest || errorFields(t, wrong)["current"] == "" {
		t.Fatalf("wrong current: %d %s", wrong.status, wrong.body)
	}
	if ok.status != http.StatusNoContent {
		t.Fatalf("change: %d %s", ok.status, ok.body)
	}
	if r, _ := h.self(current.Token); r.status != http.StatusOK {
		t.Fatal("current session must survive")
	}
	if r, _ := h.self(other.Token); r.status != http.StatusUnauthorized {
		t.Fatal("other sessions must be revoked")
	}
}

func TestSettingsAndProfile(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	lr := h.login("ana@example.com", false)

	empty := h.do(req{method: http.MethodGet, path: "/api/v1/users/self/settings", headers: bearer(lr.Token)})
	put := h.do(req{method: http.MethodPut, path: "/api/v1/users/self/settings", headers: bearer(lr.Token), raw: []byte(`{"theme":"glassdark","locale":"es"}`)})
	got := h.do(req{method: http.MethodGet, path: "/api/v1/users/self/settings", headers: bearer(lr.Token)})
	notObject := h.do(req{method: http.MethodPut, path: "/api/v1/users/self/settings", headers: bearer(lr.Token), raw: []byte(`[1,2]`)})
	tooBig := h.do(req{method: http.MethodPut, path: "/api/v1/users/self/settings", headers: bearer(lr.Token), raw: []byte(`{"x":"` + strings.Repeat("a", 70<<10) + `"}`)})

	if string(empty.body) != "{}" || put.status != http.StatusNoContent || !contains(string(got.body), "glassdark") {
		t.Fatalf("empty=%s put=%d got=%s", empty.body, put.status, got.body)
	}
	if got.header.Get("Cache-Control") != "no-store" {
		t.Fatal("settings must not be cached")
	}
	if notObject.status != http.StatusBadRequest || tooBig.status != http.StatusRequestEntityTooLarge {
		t.Fatalf("notObject=%d tooBig=%d", notObject.status, tooBig.status)
	}

	upd := h.do(req{method: http.MethodPut, path: "/api/v1/users/self", headers: bearer(lr.Token), body: map[string]any{"name": "Ana María", "email": "ana.maria@example.com"}})
	foreignGroup := h.do(req{method: http.MethodPut, path: "/api/v1/users/self", headers: bearer(lr.Token), body: map[string]any{"name": "Ana", "email": "ana.maria@example.com", "defaultGroupId": vo.NewID().String()}})
	if upd.status != http.StatusOK || !contains(string(upd.body), "ana.maria@example.com") {
		t.Fatalf("update: %d %s", upd.status, upd.body)
	}
	if foreignGroup.status != http.StatusBadRequest {
		t.Fatalf("foreign default group: %d", foreignGroup.status)
	}
}

func TestDeleteAccountRemovesPersonalCollection(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	lr := h.login("ana@example.com", false)
	uid := mustUser(t, h, "ana@example.com")
	u, _ := h.repos.Users.FindByID(context.Background(), uid)

	r := h.do(req{method: http.MethodDelete, path: "/api/v1/users/self", headers: bearer(lr.Token)})

	if r.status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.status, r.body)
	}
	if _, err := h.repos.Groups.Get(context.Background(), vo.MustTenantID(*u.DefaultGroupID)); err == nil {
		t.Fatal("personal collection must be deleted")
	}
	if r, _ := h.self(lr.Token); r.status != http.StatusUnauthorized {
		t.Fatal("sessions must be gone")
	}
}

func TestOIDCAccountLinkingRules(t *testing.T) {
	h := newHarness(t)
	h.register("ana@example.com")
	ctx := context.Background()
	// Email sin verificar no se vincula a una cuenta local existente.
	h.oidc.claims = out.OIDCClaims{Issuer: "https://idp", Subject: "s-1", Email: "ana@example.com", EmailVerified: false}
	if _, err := h.auth.CompleteOIDC(ctx, oidcCallback()); err == nil {
		t.Fatal("unverified email must not link an existing account")
	}
	// Verificado: se vincula y abre sesión.
	h.oidc.claims.EmailVerified = true
	tokens, err := h.auth.CompleteOIDC(ctx, oidcCallback())
	if err != nil || tokens.Token == "" {
		t.Fatalf("link verified: %v", err)
	}
	u, _ := h.repos.Users.FindByEmail(ctx, vo.MustEmail("ana@example.com"))
	if !u.IsOIDC() || !u.HasLocalPassword() {
		t.Fatalf("user = %+v", u)
	}
	// Usuario nuevo: cuenta OIDC con colección personal y sesión de 28 días.
	h.oidc.claims = out.OIDCClaims{Issuer: "https://idp", Subject: "s-2", Email: "new@example.com", Name: "New"}
	tokens, err = h.auth.CompleteOIDC(ctx, oidcCallback())
	if err != nil || tokens.ExpiresAt.Sub(h.clock.Now()) < 27*24*time.Hour {
		t.Fatalf("provision: %v %+v", err, tokens)
	}
	nu, _ := h.repos.Users.FindByEmail(ctx, vo.MustEmail("new@example.com"))
	if nu.DefaultGroupID == nil || nu.HasLocalPassword() {
		t.Fatalf("new oidc user = %+v", nu)
	}
	// State distinto -> 401 sin llamar al IdP.
	bad := oidcCallback()
	bad.State = "other"
	if _, err := h.auth.CompleteOIDC(ctx, bad); err == nil {
		t.Fatal("state mismatch must fail")
	}
	if h.audit.count(out.AuditOIDCCallback, out.OutcomeSuccess) != 2 || h.audit.count(out.AuditOIDCCallback, out.OutcomeFailure) != 2 {
		t.Fatal("expected auth.oidc.callback audit events")
	}
}

func oidcCallback() dto.OIDCCallbackCmd {
	return dto.OIDCCallbackCmd{Code: "c", State: "s", ExpectedState: "s", Nonce: "n", PKCEVerifier: "v"}
}

func TestOIDCLoginRedirectSetsPKCECookies(t *testing.T) {
	h := newHarness(t)

	r := h.do(req{method: http.MethodGet, path: "/api/v1/users/login/oidc"})

	if r.status != http.StatusFound || !strings.HasPrefix(r.header.Get("Location"), "https://idp.example/auth") {
		t.Fatalf("redirect: %d %s", r.status, r.header.Get("Location"))
	}
	for _, name := range []string{"oidc_state", "oidc_nonce", "oidc_pkce_verifier"} {
		c := cookieNamed(r.cookies, name)
		if c == nil || !c.HttpOnly || len(c.Value) < 43 {
			t.Fatalf("cookie %s = %+v", name, c)
		}
	}
}
