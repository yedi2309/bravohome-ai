// Command bravohome es el Composition Root: carga la configuración, cablea
// adaptadores, casos de uso y router (inyección manual de dependencias) y
// arranca el servidor HTTP con apagado ordenado.
//
// Subcomandos:
//
//	bravohome                               arranca el servidor
//	bravohome reset-password --email=EMAIL  imprime un enlace de restablecimiento
//
//	@title						BravoHome API
//	@version					1.0
//	@description				API de inventario doméstico multi-colección.
//	@servers.url				/api
//	@securityDefinitions.apikey	Bearer
//	@in							header
//	@name						Authorization
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/cli"
	httpapi "github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/apidocs"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/mid"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/static"
	v1 "github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/v1"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/worker"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/ws"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/ai"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/barcode"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/iconify"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/imagesearch"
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
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/usecases"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	"github.com/yedi2309/bravohome-ai/backend/internal/infrastructure/audit"
	"github.com/yedi2309/bravohome-ai/backend/internal/infrastructure/config"
	_ "github.com/yedi2309/bravohome-ai/backend/internal/infrastructure/sqlite" // registra "sqlite3"
)

// Variables fijadas con -ldflags "-X main.version=...".
var (
	version   = "dev"
	commit    = "none"
	buildTime = "unknown"
)

func main() {
	if err := run(); err != nil {
		if errors.Is(err, config.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "bravohome:", err)
		os.Exit(1)
	}
}

// app es el grafo de dependencias cableado.
type app struct {
	cfg     *config.Config
	log     zerolog.Logger
	db      *persistence.DB
	auth    *usecases.AuthUseCase
	handler http.Handler
	// Trabajos en segundo plano (Fase 5).
	consumers    *worker.Consumers
	scheduler    *worker.Scheduler
	housekeeping *usecases.HousekeepingUseCase
	seeder       *usecases.DemoSeedUseCase
	// closers se ejecutan en orden inverso al apagar (hub, motor de
	// búsqueda, bus de eventos).
	closers []func()
}

// close libera los recursos de la aplicación.
func (a *app) close() {
	for i := len(a.closers) - 1; i >= 0; i-- {
		a.closers[i]()
	}
	_ = a.db.Close()
}

func run() error {
	cfg, err := config.Load(version)
	if err != nil {
		return err
	}
	log := newLogger(cfg)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	a, err := wire(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer a.close()

	if args := cfg.Args; len(args) > 0 {
		return runCommand(ctx, a, args)
	}
	return serve(ctx, a)
}

func newLogger(cfg *config.Config) zerolog.Logger {
	level, err := zerolog.ParseLevel(cfg.Log.Level)
	if err != nil {
		level = zerolog.InfoLevel
	}
	var l zerolog.Logger
	if cfg.Log.Format == "json" {
		l = zerolog.New(os.Stdout)
	} else {
		l = zerolog.New(zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339})
	}
	return l.Level(level).With().Timestamp().Str("service", "bravohome").Logger()
}

// wire construye todas las dependencias (DI manual).
func wire(ctx context.Context, cfg *config.Config, log zerolog.Logger) (*app, error) {
	if cfg.Database.Driver == persistence.DriverSQLite {
		if err := ensureSQLiteDir(cfg.Database.SqlitePath); err != nil {
			return nil, err
		}
	}
	db, err := persistence.Open(ctx, cfg.Database.Driver, cfg.Database.DSN())
	if err != nil {
		return nil, err
	}
	repos := repo.New(db.Client, db.Dialect)
	auditLog := audit.FromLogger(log)
	bus := pubsub.NewEventBus(log)
	closers := []func(){bus.Close}
	fail := func(err error) (*app, error) {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
		_ = db.Close()
		return nil, err
	}
	engine, err := newSearchEngine(cfg, db, repos, bus, log)
	if err != nil {
		return fail(err)
	}
	if c, ok := engine.(interface{ Close() }); ok {
		closers = append(closers, c.Close)
	}

	blobs, err := storage.Open(ctx, cfg.Storage.ConnString, cfg.Storage.PrefixPath)
	if err != nil {
		return fail(err)
	}
	closers = append(closers, func() { _ = blobs.Close() })
	queue, err := pubsub.OpenQueue(ctx, cfg.Database.PubSubConnString,
		out.QueueThumbnails, out.QueueCollectionExport, out.QueueCollectionImport)
	if err != nil {
		return fail(err)
	}
	closers = append(closers, queue.Close)
	notifierPolicy, err := notifierPolicy(cfg)
	if err != nil {
		return fail(err)
	}
	mailer, err := notify.NewSMTPMailer(notify.SMTPConfig{
		Host: cfg.Mailer.Host, Port: cfg.Mailer.Port, Username: cfg.Mailer.Username,
		Password: cfg.Mailer.Password.Reveal(), From: cfg.Mailer.From,
	})
	if err != nil {
		return fail(err)
	}

	hasher, err := security.NewArgon2idHasher(security.DefaultArgon2Params)
	if err != nil {
		return fail(err)
	}
	secrets, err := security.NewOpaqueTokenService([]byte(cfg.Auth.APIKeyPepper.Reveal()))
	if err != nil {
		return fail(err)
	}
	baseURL := strings.TrimRight(cfg.Options.Hostname, "/")
	oidc := security.NewOIDCAdapter(security.OIDCOptions{
		Enabled:            cfg.OIDC.Enabled,
		IssuerURL:          cfg.OIDC.IssuerURL,
		DiscoveryURL:       cfg.OIDC.DiscoveryURL,
		ClientID:           cfg.OIDC.ClientID,
		ClientSecret:       cfg.OIDC.ClientSecret.Reveal(),
		RedirectURL:        baseURL + "/api/v1/users/login/oidc/callback",
		Scopes:             strings.Fields(cfg.OIDC.Scope),
		AllowedGroups:      cfg.OIDC.AllowedGroups,
		GroupClaim:         cfg.OIDC.GroupClaim,
		EmailClaim:         cfg.OIDC.EmailClaim,
		NameClaim:          cfg.OIDC.NameClaim,
		EmailVerifiedClaim: cfg.OIDC.EmailVerifiedClaim,
		VerifyEmail:        cfg.OIDC.VerifyEmail,
		Timeout:            cfg.OIDC.RequestTimeout,
	})

	bootstrap := usecases.NewGroupBootstrap(repos.UoW, repos.EntityTypes, repos.Entities, repos.Tags, cfg.Options.AutoIncrementAssetID)
	deps := &usecases.IdentityDeps{
		UoW: repos.UoW, Users: repos.Users, Tokens: repos.Tokens, APIKeys: repos.APIKeys,
		Groups: repos.Groups, Invitations: repos.Invitations, Bootstrap: bootstrap,
		Hasher: hasher, Secrets: secrets, OIDC: oidc, Audit: auditLog, Clock: out.SystemClock{}, Events: bus,
	}
	if mailer.Enabled() {
		deps.Mailer = mailer
	}
	opts := usecases.IdentityOptions{
		AllowRegistration: cfg.Options.AllowRegistration,
		AllowLocalLogin:   cfg.Options.AllowLocalLogin,
		Demo:              cfg.Demo,
		BaseURL:           baseURL,
		DefaultCurrency:   vo.DefaultCurrency,
	}
	authUC, err := usecases.NewAuthUseCase(deps, opts)
	if err != nil {
		return fail(err)
	}
	userUC, err := usecases.NewUserUseCase(deps, opts)
	if err != nil {
		return fail(err)
	}
	sessions, err := usecases.NewSessionResolver(deps)
	if err != nil {
		return fail(err)
	}

	groupUC, err := usecases.NewGroupUseCase(deps, repos.Statistics, opts)
	if err != nil {
		return fail(err)
	}
	cdeps := &usecases.CollectionDeps{
		UoW: repos.UoW, Entities: repos.Entities, EntityTypes: repos.EntityTypes, Tags: repos.Tags,
		Templates: repos.Templates, Maintenance: repos.Maintenance, Notifiers: repos.Notifiers,
		Attachments: repos.Attachments, Search: engine, Events: bus, Audit: auditLog, Clock: out.SystemClock{},
		Notify: notify.NewShoutrrrSender(notifierPolicy, auditLog, 0), Blobs: blobs,
	}
	copts := usecases.CollectionOptions{AutoIncrementAssetID: cfg.Options.AutoIncrementAssetID, SearchLimit: cfg.Search.Meilisearch.MaxHits}
	entityUC, err := usecases.NewEntityUseCase(cdeps, copts)
	if err != nil {
		return fail(err)
	}
	taxonomyUC, err := usecases.NewTaxonomyUseCase(cdeps, copts)
	if err != nil {
		return fail(err)
	}
	maintenanceUC, err := usecases.NewMaintenanceUseCase(cdeps)
	if err != nil {
		return fail(err)
	}
	mdeps := &usecases.MediaDeps{
		Blobs: blobs, Hasher: storage.Blake3Hasher{}, Spooler: storage.TempSpooler{}, Queue: queue,
		CSV: reporting.CSVCodec{}, Archive: &reporting.ZipArchive{Limits: reporting.DefaultBackupLimits(cfg.Web.MaxImportSize << 20)},
		Snapshots: repos.Snapshots, Exports: repos.Exports, Groups: repos.Groups,
	}
	if cfg.Thumbnail.Enabled {
		mdeps.Images = imaging.Processor{}
	}
	mopts := usecases.MediaOptions{
		MaxUploadBytes: cfg.Web.MaxUploadSize << 20, Thumbnails: cfg.Thumbnail.Enabled,
		ThumbnailWidth: cfg.Thumbnail.Width, ThumbnailHeight: cfg.Thumbnail.Height, Demo: cfg.Demo, AppVersion: version,
	}
	attachmentUC, err := usecases.NewAttachmentUseCase(cdeps, mdeps, mopts)
	if err != nil {
		return fail(err)
	}
	transferUC, err := usecases.NewTransferUseCase(cdeps, mdeps, copts, mopts)
	if err != nil {
		return fail(err)
	}
	actionsUC, err := usecases.NewActionsUseCase(cdeps, mdeps, copts, mopts)
	if err != nil {
		return fail(err)
	}
	housekeeping, err := usecases.NewHousekeepingUseCase(repos.Tokens, repos.Invitations, cdeps, transferUC, copts)
	if err != nil {
		return fail(err)
	}
	labelUC, printer, err := newLabelUseCase(cfg, cdeps, repos, baseURL)
	if err != nil {
		return fail(err)
	}
	// El dialer de la guardia audita con context.Background(): el bloqueo
	// ocurre al conectar, fuera del contexto de quien construye el cliente.
	// Claves de IA de cada usuario, cifradas con una clave derivada del
	// pepper (ADR-021).
	secretBox, err := security.NewSecretBox([]byte(cfg.Auth.APIKeyPepper.Reveal()))
	if err != nil {
		return fail(err)
	}
	aiSettingsUC, err := usecases.NewAISettingsUseCase(repos.AICredentials, secretBox)
	if err != nil {
		return fail(err)
	}
	productUC, err := newProductUseCase(cfg, auditLog, blobs, aiSettingsUC) //nolint:contextcheck // ver comentario
	if err != nil {
		return fail(err)
	}
	jobs := &jobRunner{attachments: attachmentUC, transfer: transferUC}
	workerLog := log.With().Str("component", "worker").Logger()

	hub := ws.NewHub(bus, log, ws.PingInterval)
	closers = append(closers, func() { _ = hub.Close() })

	controller := &v1.Controller{
		Auth: authUC, Users: userUC, OIDCStateExpiry: cfg.OIDC.StateExpiry,
		Groups: groupUC, Entities: entityUC, Taxonomy: taxonomyUC, Maintenance: maintenanceUC,
		Attachments: attachmentUC, Transfer: transferUC, Actions: actionsUC,
		Labels: labelUC, Products: productUC, AISettings: aiSettingsUC, MaxParseMemory: cfg.Web.MaxParseMemory << 20,
		Status: v1.StatusInfo{
			Version: version, Commit: commit, BuildTime: buildTime, Demo: cfg.Demo,
			AllowRegistration: cfg.Options.AllowRegistration, LabelPrinting: printer.Enabled(),
			OIDCEnabled: cfg.OIDC.Enabled, OIDCButtonText: cfg.OIDC.ButtonText, OIDCAutoRedirect: cfg.OIDC.AutoRedirect,
			AllowLocalLogin: cfg.Options.AllowLocalLogin, Telemetry: cfg.Otel.Enabled && cfg.Otel.ProxyEnabled,
		},
	}
	rl := cfg.Auth.RateLimit
	router, _ := httpapi.New(httpapi.Config{
		Logger: log, TrustProxy: cfg.Options.TrustProxy,
		MaxBody: cfg.Web.MaxBodyBytes(), MaxImportBody: cfg.Web.MaxImportBodyBytes(),
		AuthLimiter: mid.FailureLimiterConfig{
			Enabled: rl.Enabled, Window: rl.Window, MaxAttempts: rl.MaxAttempts,
			BaseBackoff: rl.BaseBackoff, MaxBackoff: rl.MaxBackoff,
		},
		Sessions: sessions, Controller: controller, Events: hub,
		APIDocs: apidocs.Handler(), SPA: static.New(),
	})
	a := &app{
		cfg: cfg, log: log, db: db, auth: authUC, handler: router, closers: closers,
		consumers:    worker.NewConsumers(queue, jobs, workerLog),
		scheduler:    worker.NewScheduler(workerLog, time.Now, worker.DefaultTasks(housekeeping, maintenanceUC)...),
		housekeeping: housekeeping,
	}
	if cfg.Demo {
		a.seeder = usecases.NewDemoSeedUseCase(authUC, transferUC, cfg.DemoPassword.Reveal())
	}
	return a, nil
}

// jobRunner une los casos de uso que procesan las colas (in.JobRunner).
type jobRunner struct {
	attachments *usecases.AttachmentUseCase
	transfer    *usecases.TransferUseCase
}

func (j *jobRunner) GenerateThumbnail(ctx context.Context, job dto.ThumbnailJob) error {
	return j.attachments.GenerateThumbnail(ctx, job)
}

func (j *jobRunner) RunExport(ctx context.Context, job dto.TransferJob) error {
	return j.transfer.RunExport(ctx, job)
}

func (j *jobRunner) RunImport(ctx context.Context, job dto.TransferJob) error {
	return j.transfer.RunImport(ctx, job)
}

// newLabelUseCase cablea el renderizador y la impresora de etiquetas
// (BRAVOHOME_LABEL_MAKER_*).
func newLabelUseCase(cfg *config.Config, cdeps *usecases.CollectionDeps, repos *repo.Repositories, baseURL string) (*usecases.LabelUseCase, *labelmaker.CommandPrinter, error) {
	lm := cfg.LabelMaker
	renderer, err := labelmaker.NewRenderer(labelmaker.Options{RegularFontPath: lm.RegularFontPath, BoldFontPath: lm.BoldFontPath})
	if err != nil {
		return nil, nil, err
	}
	printer, err := labelmaker.NewCommandPrinter(lm.PrintCommand, labelmaker.DefaultPrintTimeout)
	if err != nil {
		return nil, nil, fmt.Errorf("LABEL_MAKER_PRINT_COMMAND: %w", err)
	}
	uc, err := usecases.NewLabelUseCase(cdeps,
		usecases.LabelDeps{Templates: repos.LabelTemplates, Renderer: renderer, Printer: printer},
		usecases.LabelOptions{BaseURL: baseURL, Quick: usecases.QuickLabelOptions{
			Width: lm.Width, Height: lm.Height, Padding: lm.Padding, Margin: lm.Margin,
			FontSize: lm.FontSize, AdditionalInformation: lm.AdditionalInformation,
		}})
	return uc, printer, err
}

// externalTimeout es el plazo de cada descarga de un tercero (fotos,
// páginas, códigos de barras e Iconify).
const externalTimeout = 10 * time.Second

// newProductUseCase cablea IA, códigos de barras e Iconify. Todos los
// clientes salientes usan la guardia SSRF publicOnly y auditan los bloqueos.
func newProductUseCase(cfg *config.Config, auditLog out.SecurityAuditLogger, blobs out.BlobStore, aiKeys usecases.AIKeyResolver) (*usecases.ProductUseCase, error) {
	guarded := func(component string, timeout time.Duration) *http.Client {
		return security.NewGuard(component, security.PublicOnlyPolicy(), auditLog).HTTPClient(timeout)
	}
	cloud := ai.NewEnricher(ai.Options{
		GeminiKey: cfg.AI.GeminiAPIKey.Reveal(), VisionKey: cfg.AI.VisionAPIKey.Reveal(), Model: cfg.AI.GeminiModel,
		Country: cfg.AI.Country, Currency: cfg.AI.Currency, PreferredShop: cfg.AI.PreferredShop,
		API: guarded("ai", cfg.AI.Timeout), Web: &webfetch.Fetcher{Client: guarded("ai", externalTimeout)},
	})
	var enricher out.AIEnricher = cloud
	if cfg.AI.OllamaURL != "" {
		// IA local primero y Gemini después (ADR-020). Ollama lo fija el
		// operador y vive en la red local o de Docker: se admiten redes
		// privadas y loopback, pero no los metadatos cloud.
		local := security.NetPolicy{BlockCloudMetadata: true, DNS64Nets: security.DefaultDNS64Nets}
		enricher = ai.NewChainEnricher(ai.NewOllamaEnricher(ai.OllamaOptions{
			URL: cfg.AI.OllamaURL, Model: cfg.AI.OllamaModel, Images: imaging.Processor{},
			API: security.NewGuard("ai-local", local, auditLog).HTTPClient(cfg.AI.OllamaTimeout),
		}), cloud)
	}
	barcodeClient := guarded("barcode", externalTimeout)
	barcodes := barcode.New(barcode.Options{
		SpiderToken: cfg.Barcode.TokenBarcodespider.Reveal(), OpenFactsContact: cfg.Barcode.OpenFoodFactsContact,
		API:    &webfetch.Fetcher{Client: barcodeClient},
		Images: &webfetch.Fetcher{Client: barcodeClient, HTTPSOnly: true},
	})
	icons := &iconify.Fetcher{Web: &webfetch.Fetcher{Client: guarded("iconify", externalTimeout)}}
	images, err := newImageSearch(cfg, auditLog, guarded)
	if err != nil {
		return nil, err
	}
	// Proveedor propio de cada usuario (ADR-021): mismas guardias SSRF y
	// plazos que la IA del servidor.
	userAI := ai.NewFactory(ai.FactoryOptions{
		Country: cfg.AI.Country, Currency: cfg.AI.Currency, PreferredShop: cfg.AI.PreferredShop,
		API: guarded("ai", cfg.AI.Timeout), Web: &webfetch.Fetcher{Client: guarded("ai", externalTimeout)},
		Images: imaging.Processor{},
	})
	return usecases.NewProductUseCase(usecases.ProductDeps{
		AI: enricher, AIKeys: aiKeys, AIFactory: userAI,
		Barcodes: barcodes, Images: images, Icons: icons, SVG: security.SVGSanitizer{},
		Blobs: blobs, Spooler: storage.TempSpooler{},
	})
}

// newImageSearch cablea Wikimedia y SearXNG. SearXNG la configura el
// administrador y puede estar en la red local, así que su guardia solo
// bloquea los metadatos cloud y las redes reservadas; las fotos que
// devuelve se descargan siempre con la guardia publicOnly. Devuelve nil
// (503) si no hay proveedores.
func newImageSearch(cfg *config.Config, auditLog out.SecurityAuditLogger, guarded func(string, time.Duration) *http.Client) (out.ImageSearch, error) {
	is := cfg.ImageSearch
	if !is.Wikimedia && is.SearxngURL == "" {
		return nil, nil
	}
	searx := security.NewGuard("imagesearch", security.NetPolicy{
		BlockBogonNets: true, BlockCloudMetadata: true, DNS64Nets: security.DefaultDNS64Nets,
	}, auditLog).HTTPClient(externalTimeout)
	s, err := imagesearch.New(imagesearch.Options{
		Wikimedia:  is.Wikimedia,
		SearXNGURL: is.SearxngURL,
		API:        &webfetch.Fetcher{Client: guarded("imagesearch", externalTimeout)},
		SearXNG:    &webfetch.Fetcher{Client: searx},
		Images:     &webfetch.Fetcher{Client: guarded("imagesearch", externalTimeout)},
	})
	if err != nil {
		return nil, fmt.Errorf("IMAGE_SEARCH_SEARXNG_URL: %w", err)
	}
	return s, nil
}

// notifierPolicy traduce BRAVOHOME_NOTIFIER_* a la política SSRF.
func notifierPolicy(cfg *config.Config) (security.NetPolicy, error) {
	n := cfg.Notifier
	allow, err := security.ParsePrefixes(n.AllowNets)
	if err != nil {
		return security.NetPolicy{}, fmt.Errorf("NOTIFIER_ALLOW_NETS: %w", err)
	}
	block, err := security.ParsePrefixes(n.BlockNets)
	if err != nil {
		return security.NetPolicy{}, fmt.Errorf("NOTIFIER_BLOCK_NETS: %w", err)
	}
	dns64, err := security.ParsePrefixes(n.DNS64Nets)
	if err != nil {
		return security.NetPolicy{}, fmt.Errorf("NOTIFIER_DNS64_NETS: %w", err)
	}
	return security.NetPolicy{
		BlockLocalhost: n.BlockLocalhost, BlockLocalNets: n.BlockLocalNets, BlockBogonNets: n.BlockBogonNets,
		BlockCloudMetadata: n.BlockCloudMetadata, AllowNets: allow, BlockNets: block, DNS64Nets: dns64,
	}, nil
}

// newSearchEngine elige el motor de BRAVOHOME_SEARCH_DRIVER (ADR-006).
func newSearchEngine(cfg *config.Config, db *persistence.DB, repos *repo.Repositories, bus out.EventPublisher, log zerolog.Logger) (out.SearchEngine, error) {
	if cfg.Search.Driver != "meilisearch" {
		return search.NewDatabaseSearch(db.SQL, db.Dialect), nil
	}
	m := cfg.Search.Meilisearch
	return search.NewMeilisearch(search.MeilisearchOptions{
		Host: m.Host, APIKey: m.APIKey.Reveal(), Index: m.Index, MaxHits: m.MaxHits,
	}, repos.Entities, repos.Tags, bus, log.With().Str("component", "meilisearch").Logger())
}

// ensureSQLiteDir crea el directorio del fichero SQLite si no existe.
func ensureSQLiteDir(dsn string) error {
	path, _, _ := strings.Cut(strings.TrimPrefix(dsn, "file:"), "?")
	if path == "" || path == ":memory:" {
		return nil
	}
	dir := path[:max(strings.LastIndexAny(path, `/\`), 0)]
	if dir == "" {
		return nil
	}
	return os.MkdirAll(dir, 0o750)
}

func runCommand(ctx context.Context, a *app, args []string) error {
	return cli.Run(ctx, args, a.auth, os.Stdout)
}

// startBackground ejecuta las tareas de arranque (Asset IDs, semilla demo) y
// lanza workers y scheduler. La función devuelta espera a que terminen.
func startBackground(ctx context.Context, a *app) (wait func()) {
	if n, err := a.housekeeping.EnsureAllAssetIDs(ctx); err != nil {
		a.log.Error().Err(err).Msg("ensure asset ids failed")
	} else if n > 0 {
		a.log.Info().Int("assigned", n).Msg("asset ids assigned")
	}
	if a.seeder != nil {
		if err := a.seeder.SeedDemo(ctx); err != nil {
			a.log.Error().Err(err).Msg("demo seed failed")
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() { a.consumers.Run(ctx) })
	wg.Go(func() { a.scheduler.Run(ctx) })
	return wg.Wait
}

func serve(ctx context.Context, a *app) error {
	cfg := a.cfg
	srv := &http.Server{
		Addr:              cfg.Web.Addr(),
		Handler:           a.handler,
		ReadTimeout:       cfg.Web.ReadTimeout,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      cfg.Web.WriteTimeout,
		IdleTimeout:       cfg.Web.IdleTimeout,
		MaxHeaderBytes:    1 << 20,
	}
	bgCtx, stopBackground := context.WithCancel(ctx)
	waitBackground := startBackground(bgCtx, a)
	defer func() { stopBackground(); waitBackground() }()
	errc := make(chan error, 2)
	go func() {
		a.log.Info().Str("addr", srv.Addr).Str("version", version).Str("mode", cfg.Mode).
			Str("db", cfg.Database.Driver).Msg("listening")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()

	var debug *http.Server
	if cfg.Debug.Enabled {
		debug = debugServer(cfg.Debug.Port)
		go func() {
			a.log.Warn().Str("addr", debug.Addr).Msg("debug server enabled (loopback only)")
			if err := debug.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errc <- err
			}
		}()
	}

	select {
	case <-ctx.Done():
	case err := <-errc:
		return err
	}
	a.log.Info().Msg("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if debug != nil {
		_ = debug.Shutdown(shutdownCtx)
	}
	return srv.Shutdown(shutdownCtx)
}

// debugServer expone pprof solo en 127.0.0.1 (OWASP A05).
func debugServer(port int) *http.Server {
	m := http.NewServeMux()
	m.HandleFunc("/debug/pprof/", pprof.Index)
	m.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	m.HandleFunc("/debug/pprof/profile", pprof.Profile)
	m.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	m.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return &http.Server{
		Addr: net.JoinHostPort("127.0.0.1", fmt.Sprint(port)), Handler: m,
		ReadHeaderTimeout: 5 * time.Second,
	}
}
