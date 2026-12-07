// Package httpapi monta el router Chi de BravoHome con las cadenas de
// middleware de la sección 4.2:
//
//	userMW  = mwAuthToken -> mwTenant -> mwRoles(OR, "user")
//	ownerMW = userMW -> mwGroupOwner
//	assetMW = mwAuthToken -> mwTenant -> mwRoles(OR, "user", "attachments")
package httpapi

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/mid"
	v1 "github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/v1"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// ImportPath es la ruta con límite de cuerpo ampliado (backups ZIP).
const ImportPath = "/api/v1/group/import"

// Config configura el router.
type Config struct {
	Logger        zerolog.Logger
	TrustProxy    bool
	MaxBody       int64 // MaxUploadSize + 1 MB
	MaxImportBody int64 // MaxImportSize + 1 MB

	AuthLimiter mid.FailureLimiterConfig
	// RegisterPerMinute es el límite de registerLimiter (5).
	RegisterPerMinute int

	Sessions   in.SessionResolver
	Controller *v1.Controller
	// SPA sirve la interfaz embebida (Fase 8); nil responde 404 JSON.
	SPA http.Handler
	Now func() time.Time
}

// Chains son las cadenas de middleware para que fases posteriores monten sus
// rutas con la misma protección.
type Chains struct {
	User  func(http.Handler) http.Handler
	Owner func(http.Handler) http.Handler
	Asset func(http.Handler) http.Handler
	// WS es userMW admitiendo token de sesión en ?access_token.
	WS func(http.Handler) http.Handler
}

func chain(mws ...func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		for i := len(mws) - 1; i >= 0; i-- {
			h = mws[i](h)
		}
		return h
	}
}

// NewChains construye userMW, ownerMW, assetMW y la variante WebSocket.
func NewChains(sessions in.SessionResolver) Chains {
	a := &mid.Auth{Sessions: sessions}
	user := chain(a.Token(mid.TokenOptions{}), a.Tenant, mid.Roles(vo.AuthRoleUser))
	return Chains{
		User:  user,
		Owner: chain(user, mid.GroupOwner),
		Asset: chain(a.Token(mid.TokenOptions{}), a.Tenant, mid.Roles(vo.AuthRoleUser, vo.AuthRoleAttachments)),
		WS:    chain(a.Token(mid.TokenOptions{AllowQuerySession: true}), a.Tenant, mid.Roles(vo.AuthRoleUser)),
	}
}

// New devuelve el router completo y las cadenas para montar más rutas.
func New(cfg Config) (chi.Router, Chains) {
	if cfg.RegisterPerMinute <= 0 {
		cfg.RegisterPerMinute = 5
	}
	cfg.AuthLimiter.Now = cfg.Now
	r := chi.NewRouter()
	r.Use(
		middleware.RequestID,
		mid.ClientInfo(cfg.TrustProxy),
		mid.Logger(cfg.Logger),
		mid.Recoverer,
		mid.SecurityHeaders,
		mid.MaxBodySize(cfg.MaxBody, map[string]int64{ImportPath: cfg.MaxImportBody}),
	)
	chains := NewChains(cfg.Sessions)
	authLimiter := mid.NewFailureLimiter(cfg.AuthLimiter).Handler
	registerLimiter := mid.NewRateLimiter(cfg.RegisterPerMinute, time.Minute, cfg.Now).Handler
	c := cfg.Controller
	h := v1.H

	r.Route("/api", func(api chi.Router) {
		api.Use(mid.APIHeaders)
		api.Route("/v1", func(r chi.Router) {
			r.Method(http.MethodGet, "/status", h(c.HandleStatus))

			r.Route("/users", func(r chi.Router) {
				r.With(registerLimiter).Method(http.MethodPost, "/register", h(c.HandleRegister))
				r.With(authLimiter).Method(http.MethodPost, "/login", h(c.HandleLogin))
				r.With(authLimiter).Method(http.MethodPost, "/forgot-password", h(c.HandleForgotPassword))
				r.With(authLimiter).Method(http.MethodPost, "/reset-password", h(c.HandleResetPassword))
				r.With(authLimiter).Method(http.MethodGet, "/login/oidc", h(c.HandleOIDCLogin))
				r.With(authLimiter).Method(http.MethodGet, "/login/oidc/callback", h(c.HandleOIDCCallback))

				r.Group(func(r chi.Router) {
					r.Use(chains.User)
					r.Method(http.MethodPost, "/logout", h(c.HandleLogout))
					r.Method(http.MethodPost, "/logout/all", h(c.HandleLogoutAll))
					r.Method(http.MethodGet, "/refresh", h(c.HandleRefresh))
					r.Method(http.MethodGet, "/self", h(c.HandleSelf))
					r.Method(http.MethodPut, "/self", h(c.HandleSelfUpdate))
					r.Method(http.MethodDelete, "/self", h(c.HandleSelfDelete))
					r.Method(http.MethodGet, "/self/settings", h(c.HandleGetSettings))
					r.Method(http.MethodPut, "/self/settings", h(c.HandlePutSettings))
					r.Method(http.MethodPut, "/self/change-password", h(c.HandleChangePassword))
					r.Method(http.MethodGet, "/self/api-keys", h(c.HandleListAPIKeys))
					r.Method(http.MethodPost, "/self/api-keys", h(c.HandleCreateAPIKey))
					r.Method(http.MethodDelete, "/self/api-keys/{id}", h(c.HandleDeleteAPIKey))
				})
			})
		})
		api.NotFound(func(w http.ResponseWriter, r *http.Request) {
			web.JSON(w, http.StatusNotFound, web.ErrorBody{Error: "not found"})
		})
		api.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			web.JSON(w, http.StatusMethodNotAllowed, web.ErrorBody{Error: "method not allowed"})
		})
	})

	if cfg.SPA != nil {
		r.Handle("/*", cfg.SPA)
	} else {
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			web.JSON(w, http.StatusNotFound, web.ErrorBody{Error: "not found"})
		})
	}
	return r, chains
}
