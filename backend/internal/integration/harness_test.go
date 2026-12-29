// Package integration prueba la pila HTTP completa (router, middleware,
// casos de uso, adaptadores de seguridad y repositorios Ent sobre SQLite)
// tal como la cablea el Composition Root. Es un paquete solo de tests.
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"

	httpapi "github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/mid"
	v1 "github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/v1"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/worker"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/ws"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/imaging"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/labelmaker"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/notify"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/repo"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/pubsub"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/reporting"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/search"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/security"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/storage"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/usecases"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	_ "github.com/yedi2309/bravohome-ai/backend/internal/infrastructure/sqlite"
)

const (
	pepper   = "integration-test-pepper-0123456789abcdef"
	password = "correct horse battery staple"
)

// clock es un reloj controlable compartido por casos de uso y limitadores.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *clock) Advance(d time.Duration) { c.mu.Lock(); c.now = c.now.Add(d); c.mu.Unlock() }

// countingHasher registra las llamadas a DummyVerify (igualación temporal).
type countingHasher struct {
	out.PasswordHasher
	mu    sync.Mutex
	dummy int
}

func (h *countingHasher) DummyVerify(p string) {
	h.mu.Lock()
	h.dummy++
	h.mu.Unlock()
	h.PasswordHasher.DummyVerify(p)
}

type auditSpy struct {
	mu      sync.Mutex
	records []out.AuditRecord
}

func (a *auditSpy) Record(_ context.Context, r out.AuditRecord) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.records = append(a.records, r)
}

func (a *auditSpy) count(ev out.AuditEvent, outcome out.Outcome) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, r := range a.records {
		if r.Event == ev && (outcome == "" || r.Outcome == outcome) {
			n++
		}
	}
	return n
}

type mailSpy struct {
	mu   sync.Mutex
	sent []out.Mail
	err  error // si no es nil, Send falla
}

func (m *mailSpy) Enabled() bool { return true }

func (m *mailSpy) Send(_ context.Context, mail out.Mail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.sent = append(m.sent, mail)
	return nil
}

// stubOIDC simula un IdP ya verificado.
type stubOIDC struct {
	claims out.OIDCClaims
	err    error
}

func (s *stubOIDC) Enabled() bool { return true }

func (s *stubOIDC) AuthCodeURL(state, nonce, verifier string) string {
	return "https://idp.example/auth?state=" + state
}

func (s *stubOIDC) Exchange(context.Context, string, string, string) (out.OIDCClaims, error) {
	return s.claims, s.err
}

type harness struct {
	t      *testing.T
	srv    *httptest.Server
	router http.Handler // para recorrer las rutas (bola_test.go)
	repos  *repo.Repositories
	clock  *clock
	hasher *countingHasher
	audit  *auditSpy
	mail   *mailSpy
	oidc   *stubOIDC
	auth   *usecases.AuthUseCase
	bus    *pubsub.EventBus
	hub    *ws.Hub
	blobs  *storage.GoCloudBlobAdapter
	// transfer y cdeps permiten construir casos de uso de arranque/scheduler.
	transfer *usecases.TransferUseCase
	cdeps    *usecases.CollectionDeps
	// Fase 6: dobles de impresora, IA, códigos de barras e Iconify.
	printer *printerSpy
	ai      *aiStub
	// aiFactory registra el proveedor que eligió cada usuario (ADR-021).
	aiFactory *aiFactorySpy
	barcodes  *barcodeStub
	images    *imageStub
	icons     *iconStub
}

type options struct {
	allowRegistration bool
	demo              bool
	// faults, si no es nil, abre los repositorios y la búsqueda sobre un
	// driver que falla la operación SQL que se le indique (faults_test.go).
	faults *faultInjector
}

func newHarness(t *testing.T, mutate ...func(*options)) *harness {
	t.Helper()
	o := options{allowRegistration: true}
	for _, m := range mutate {
		m(&o)
	}
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "bh.db") + "?_pragma=busy_timeout=5000&_pragma=journal_mode=WAL"
	db, err := persistence.Open(ctx, persistence.DriverSQLite, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	client, sqlDB, logger := db.Client, db.SQL, zerolog.Nop()
	if o.faults != nil {
		sqlDB = o.faults.open(t, dsn+"&_txlock=immediate")
		client = persistence.NewClient(sqlDB, persistence.DriverSQLite)
		logger = zerolog.New(&o.faults.log)
	}
	repos := repo.New(client, db.Dialect)

	base, err := security.NewArgon2idHasher(security.Argon2Params{Memory: 1024, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32})
	if err != nil {
		t.Fatal(err)
	}
	secrets, err := security.NewOpaqueTokenService([]byte(pepper))
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{
		t: t, repos: repos, clock: &clock{now: time.Now().UTC()}, hasher: &countingHasher{PasswordHasher: base},
		audit: &auditSpy{}, mail: &mailSpy{}, oidc: &stubOIDC{},
	}
	deps := &usecases.IdentityDeps{
		UoW: repos.UoW, Users: repos.Users, Tokens: repos.Tokens, APIKeys: repos.APIKeys,
		Groups: repos.Groups, Invitations: repos.Invitations,
		Bootstrap: usecases.NewGroupBootstrap(repos.UoW, repos.EntityTypes, repos.Entities, repos.Tags, true),
		Hasher:    h.hasher, Secrets: secrets, OIDC: h.oidc, Mailer: h.mail, Audit: h.audit, Clock: h.clock,
	}
	opts := usecases.IdentityOptions{
		AllowRegistration: o.allowRegistration, AllowLocalLogin: true, Demo: o.demo,
		BaseURL: "https://bravohome.example", DefaultCurrency: "EUR",
	}
	authUC, err := usecases.NewAuthUseCase(deps, opts)
	if err != nil {
		t.Fatal(err)
	}
	authUC.WithDispatcher(func(f func()) { f() })
	h.auth = authUC
	h.bus = pubsub.NewEventBus(zerolog.Nop())
	t.Cleanup(h.bus.Close)
	deps.Events = h.bus
	userUC, _ := usecases.NewUserUseCase(deps, opts)
	sessions, _ := usecases.NewSessionResolver(deps)
	groupUC, err := usecases.NewGroupUseCase(deps, repos.Statistics, opts)
	if err != nil {
		t.Fatal(err)
	}
	cdeps := &usecases.CollectionDeps{
		UoW: repos.UoW, Entities: repos.Entities, EntityTypes: repos.EntityTypes, Tags: repos.Tags,
		Templates: repos.Templates, Maintenance: repos.Maintenance, Notifiers: repos.Notifiers,
		Attachments: repos.Attachments, Search: search.NewDatabaseSearch(sqlDB, db.Dialect),
		Events: h.bus, Audit: h.audit, Clock: h.clock,
	}
	copts := usecases.CollectionOptions{AutoIncrementAssetID: true}
	entityUC, err := usecases.NewEntityUseCase(cdeps, copts)
	if err != nil {
		t.Fatal(err)
	}
	taxonomyUC, _ := usecases.NewTaxonomyUseCase(cdeps, copts)
	maintenanceUC, _ := usecases.NewMaintenanceUseCase(cdeps)

	// Fase 5: adjuntos, CSV, backups y workers con los adaptadores reales
	// (blobs y cola en memoria).
	h.blobs = storage.NewMemory(ctx)
	cdeps.Blobs = h.blobs
	cdeps.Notify = notify.NewShoutrrrSender(security.PublicOnlyPolicy(), h.audit, 5*time.Second)
	queue, err := pubsub.OpenQueue(ctx, "mem://"+vo.NewID().String()+"-{{ .Topic }}",
		out.QueueThumbnails, out.QueueCollectionExport, out.QueueCollectionImport)
	if err != nil {
		t.Fatal(err)
	}
	mdeps := &usecases.MediaDeps{
		Blobs: h.blobs, Hasher: storage.Blake3Hasher{}, Spooler: storage.TempSpooler{Dir: t.TempDir()},
		Images: imaging.Processor{}, Queue: queue, CSV: reporting.CSVCodec{},
		Archive:   &reporting.ZipArchive{Limits: reporting.DefaultBackupLimits(2 << 20), TempDir: t.TempDir()},
		Snapshots: repos.Snapshots, Exports: repos.Exports, Groups: repos.Groups,
	}
	mopts := usecases.MediaOptions{MaxUploadBytes: 1 << 20, Thumbnails: true, ThumbnailWidth: 64, ThumbnailHeight: 64, Demo: o.demo, AppVersion: "test"}
	attachmentUC, err := usecases.NewAttachmentUseCase(cdeps, mdeps, mopts)
	if err != nil {
		t.Fatal(err)
	}
	transferUC, err := usecases.NewTransferUseCase(cdeps, mdeps, copts, mopts)
	if err != nil {
		t.Fatal(err)
	}
	h.transfer, h.cdeps = transferUC, cdeps
	actionsUC, err := usecases.NewActionsUseCase(cdeps, mdeps, copts, mopts)
	if err != nil {
		t.Fatal(err)
	}
	workerCtx, stopWorkers := context.WithCancel(context.Background())
	consumers := worker.NewConsumers(queue, jobRunner{attachmentUC, transferUC}, zerolog.Nop())
	workersDone := make(chan struct{})
	go func() { consumers.Run(workerCtx); close(workersDone) }()
	t.Cleanup(func() { stopWorkers(); <-workersDone; queue.Close() })
	// Fase 6: renderizador real; impresora, IA, códigos e Iconify simulados.
	renderer, err := labelmaker.NewRenderer(labelmaker.Options{})
	if err != nil {
		t.Fatal(err)
	}
	h.printer, h.ai, h.barcodes, h.icons = &printerSpy{enabled: true}, &aiStub{}, &barcodeStub{}, &iconStub{}
	h.images = &imageStub{}
	labelUC, err := usecases.NewLabelUseCase(cdeps,
		usecases.LabelDeps{Templates: repos.LabelTemplates, Renderer: renderer, Printer: h.printer},
		usecases.LabelOptions{BaseURL: "https://bravohome.example"})
	if err != nil {
		t.Fatal(err)
	}
	// ADR-021: claves de IA por usuario con el cifrado real y una fábrica espía.
	box, err := security.NewSecretBox([]byte(pepper))
	if err != nil {
		t.Fatal(err)
	}
	aiSettingsUC, err := usecases.NewAISettingsUseCase(repos.AICredentials, box)
	if err != nil {
		t.Fatal(err)
	}
	h.aiFactory = &aiFactorySpy{}
	productUC, err := usecases.NewProductUseCase(usecases.ProductDeps{
		AI: h.ai, AIKeys: aiSettingsUC, AIFactory: h.aiFactory,
		Barcodes: h.barcodes, Images: h.images, Icons: h.icons, SVG: security.SVGSanitizer{},
		Blobs: h.blobs, Spooler: storage.TempSpooler{Dir: t.TempDir()},
	})
	if err != nil {
		t.Fatal(err)
	}
	h.hub = ws.NewHub(h.bus, zerolog.Nop(), 50*time.Millisecond)
	t.Cleanup(func() { _ = h.hub.Close() })
	router, _ := httpapi.New(httpapi.Config{
		Logger: logger, MaxBody: 1 << 20, MaxImportBody: 2 << 20,
		NotifierTestPerMinute: 3,
		AIPerMinute:           3,
		AuthLimiter:           mid.FailureLimiterConfig{Enabled: true, Window: time.Minute, MaxAttempts: 5, BaseBackoff: 10 * time.Second, MaxBackoff: 5 * time.Minute},
		Sessions:              sessions,
		Controller: &v1.Controller{
			Auth: authUC, Users: userUC, Groups: groupUC, Entities: entityUC, Taxonomy: taxonomyUC, Maintenance: maintenanceUC,
			Attachments: attachmentUC, Transfer: transferUC, Actions: actionsUC,
			Labels: labelUC, Products: productUC, AISettings: aiSettingsUC,
			Status: v1.StatusInfo{Version: "test", AllowRegistration: true},
		},
		Events: h.hub,
		Now:    h.clock.Now,
	})
	h.router = router
	h.srv = httptest.NewServer(router)
	t.Cleanup(h.srv.Close)
	return h
}

// jobRunner une los casos de uso de los workers (como en cmd/bravohome).
type jobRunner struct {
	attachments *usecases.AttachmentUseCase
	transfer    *usecases.TransferUseCase
}

func (j jobRunner) GenerateThumbnail(ctx context.Context, job dto.ThumbnailJob) error {
	return j.attachments.GenerateThumbnail(ctx, job)
}

func (j jobRunner) RunExport(ctx context.Context, job dto.TransferJob) error {
	return j.transfer.RunExport(ctx, job)
}

func (j jobRunner) RunImport(ctx context.Context, job dto.TransferJob) error {
	return j.transfer.RunImport(ctx, job)
}

// req describe una petición de test.
type req struct {
	method, path string
	body         any
	raw          []byte
	headers      map[string]string
	cookies      []*http.Cookie
}

type resp struct {
	status  int
	header  http.Header
	cookies []*http.Cookie
	body    []byte
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
}

func (h *harness) do(r req) resp {
	h.t.Helper()
	var body io.Reader
	switch {
	case r.raw != nil:
		body = bytes.NewReader(r.raw)
	case r.body != nil:
		b, _ := json.Marshal(r.body)
		body = bytes.NewReader(b)
	}
	hr, err := http.NewRequest(r.method, h.srv.URL+r.path, body)
	if err != nil {
		h.t.Fatal(err)
	}
	if body != nil {
		hr.Header.Set("Content-Type", "application/json")
	}
	for k, v := range r.headers {
		hr.Header.Set(k, v)
	}
	for _, c := range r.cookies {
		hr.AddCookie(c)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(hr)
	if err != nil {
		h.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return resp{status: res.StatusCode, header: res.Header, cookies: res.Cookies(), body: b}
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func (h *harness) register(email string) {
	h.t.Helper()
	r := h.do(req{method: http.MethodPost, path: "/api/v1/users/register", body: map[string]any{
		"name": "Ana", "email": email, "password": password,
	}})
	if r.status != http.StatusNoContent {
		h.t.Fatalf("register: %d %s", r.status, r.body)
	}
}

// loginResult son los tokens y cookies de un login.
type loginResult struct {
	Token           string    `json:"token"`
	AttachmentToken string    `json:"attachmentToken"`
	ExpiresAt       time.Time `json:"expiresAt"`
	cookies         []*http.Cookie
}

func (h *harness) login(email string, stay bool) loginResult {
	h.t.Helper()
	r := h.do(req{method: http.MethodPost, path: "/api/v1/users/login", body: map[string]any{
		"username": email, "password": password, "stayLoggedIn": stay,
	}})
	if r.status != http.StatusOK {
		h.t.Fatalf("login: %d %s", r.status, r.body)
	}
	var lr loginResult
	r.json(h.t, &lr)
	lr.cookies = r.cookies
	return lr
}

func (h *harness) self(token string) (resp, map[string]any) {
	h.t.Helper()
	r := h.do(req{method: http.MethodGet, path: "/api/v1/users/self", headers: bearer(token)})
	var m map[string]any
	if r.status == http.StatusOK {
		r.json(h.t, &m)
	}
	return r, m
}

func cookieNamed(cs []*http.Cookie, name string) *http.Cookie {
	for _, c := range cs {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func errorFields(t *testing.T, r resp) map[string]string {
	t.Helper()
	var body struct {
		Error  string            `json:"error"`
		Fields map[string]string `json:"fields"`
	}
	r.json(t, &body)
	return body.Fields
}

func mustUser(t *testing.T, h *harness, email string) vo.ID {
	t.Helper()
	u, err := h.repos.Users.FindByEmail(context.Background(), vo.MustEmail(email))
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
