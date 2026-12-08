// Command bravohome es el Composition Root: carga la configuración, cablea
// adaptadores, casos de uso y router (inyección manual de dependencias) y
// arranca el servidor HTTP con apagado ordenado.
//
// Subcomandos:
//
//	bravohome                       arranca el servidor
//	bravohome reset-password EMAIL  imprime un enlace de restablecimiento
//
//	@title						BravoHome API
//	@version					1.0
//	@description				API de inventario doméstico multi-colección.
//	@BasePath					/api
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
	"syscall"
	"time"

	"github.com/rs/zerolog"

	httpapi "github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/mid"
	v1 "github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/v1"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/ws"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/repo"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/pubsub"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/search"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/security"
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
	hub := ws.NewHub(bus, log, ws.PingInterval)
	closers = append(closers, func() { _ = hub.Close() })

	controller := &v1.Controller{
		Auth: authUC, Users: userUC, OIDCStateExpiry: cfg.OIDC.StateExpiry,
		Groups: groupUC, Entities: entityUC, Taxonomy: taxonomyUC, Maintenance: maintenanceUC,
		Status: v1.StatusInfo{
			Version: version, Commit: commit, BuildTime: buildTime, Demo: cfg.Demo,
			AllowRegistration: cfg.Options.AllowRegistration, LabelPrinting: cfg.LabelMaker.PrintCommand != "",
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
	})
	return &app{cfg: cfg, log: log, db: db, auth: authUC, handler: router, closers: closers}, nil
}

// newSearchEngine elige el motor de BRAVOHOME_SEARCH_DRIVER (ADR-006).
func newSearchEngine(cfg *config.Config, db *persistence.DB, repos *repo.Repositories, bus out.EventPublisher, log zerolog.Logger) (out.SearchEngine, error) {
	if cfg.Search.Driver != "meilisearch" {
		return search.NewDatabaseSearch(db.SQL, db.Dialect), nil
	}
	m := cfg.Search.Meilisearch
	return search.NewMeilisearch(search.MeilisearchOptions{
		Host: m.Host, APIKey: m.APIKey.Reveal(), Index: m.Index, MaxHits: m.MaxHits,
	}, repos.Entities, bus, log.With().Str("component", "meilisearch").Logger())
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
	switch args[0] {
	case "reset-password":
		if len(args) != 2 {
			return errors.New("usage: bravohome reset-password EMAIL")
		}
		link, err := a.auth.IssueResetLink(ctx, args[1])
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(os.Stdout, link)
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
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
