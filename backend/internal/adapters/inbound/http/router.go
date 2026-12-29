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
	// NotifierTestPerMinute es el límite de notifierTestLimiter (10).
	NotifierTestPerMinute int
	// AIPerMinute es el límite de aiLimiter por usuario (10): acota el
	// coste de Gemini y Vision (OWASP LLM10).
	AIPerMinute int

	Sessions   in.SessionResolver
	Controller *v1.Controller
	// Events es el hub WebSocket de /api/v1/ws/events; nil no monta la ruta.
	Events http.Handler
	// APIDocs sirve OpenAPI y Swagger UI en /swagger/*; nil no monta la ruta.
	APIDocs http.Handler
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
	if cfg.NotifierTestPerMinute <= 0 {
		cfg.NotifierTestPerMinute = 10
	}
	if cfg.AIPerMinute <= 0 {
		cfg.AIPerMinute = 10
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
					r.Method(http.MethodGet, "/self/ai", h(c.HandleGetAISettings))
					r.Method(http.MethodPut, "/self/ai", h(c.HandlePutAISettings))
					r.Method(http.MethodPut, "/self/change-password", h(c.HandleChangePassword))
					r.Method(http.MethodGet, "/self/api-keys", h(c.HandleListAPIKeys))
					r.Method(http.MethodPost, "/self/api-keys", h(c.HandleCreateAPIKey))
					r.Method(http.MethodDelete, "/self/api-keys/{id}", h(c.HandleDeleteAPIKey))
				})
			})

			r.Method(http.MethodGet, "/currencies", h(c.HandleCurrencies))
			if cfg.Events != nil {
				r.With(chains.WS).Method(http.MethodGet, "/ws/events", cfg.Events)
			}
			mountCollection(r, chains, c)
			mountPhase5(r, chains, c, mid.NewRateLimiter(cfg.NotifierTestPerMinute, time.Minute, cfg.Now).Handler)
			mountPhase6(r, chains, c, mid.NewRateLimiter(cfg.AIPerMinute, time.Minute, cfg.Now).HandlerBy(mid.UserKey))
		})
		api.NotFound(func(w http.ResponseWriter, r *http.Request) {
			web.JSON(w, http.StatusNotFound, web.ErrorBody{Error: "not found"})
		})
		api.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			web.JSON(w, http.StatusMethodNotAllowed, web.ErrorBody{Error: "method not allowed"})
		})
	})

	if cfg.APIDocs != nil {
		r.Handle("/swagger", cfg.APIDocs)
		r.Handle("/swagger/*", cfg.APIDocs)
	}
	if cfg.SPA != nil {
		r.Handle("/*", cfg.SPA)
	} else {
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			web.JSON(w, http.StatusNotFound, web.ErrorBody{Error: "not found"})
		})
	}
	return r, chains
}

// mountCollection monta las rutas de datos de colección (secciones 4.3 C–E).
// Todas pasan por userMW; las de gestión de la colección, por ownerMW.
func mountCollection(r chi.Router, chains Chains, c *v1.Controller) {
	h := v1.H
	r.Route("/groups", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(chains.User)
			r.Method(http.MethodGet, "/all", h(c.HandleGroupsAll))
			r.Method(http.MethodPost, "/", h(c.HandleGroupCreate))
			r.Method(http.MethodGet, "/", h(c.HandleGroupGet))
			r.Method(http.MethodGet, "/members", h(c.HandleGroupMembers))
			r.Method(http.MethodGet, "/invitations", h(c.HandleInvitationsList))
			r.Method(http.MethodPost, "/invitations/{token}", h(c.HandleInvitationAccept))
			r.Method(http.MethodGet, "/statistics", h(c.HandleGroupStatistics))
			r.Method(http.MethodGet, "/statistics/purchase-price", h(c.HandleStatisticsPurchasePrice))
			r.Method(http.MethodGet, "/statistics/locations", h(c.HandleStatisticsLocations))
			r.Method(http.MethodGet, "/statistics/tags", h(c.HandleStatisticsTags))
		})
		r.Group(func(r chi.Router) {
			r.Use(chains.Owner)
			r.Method(http.MethodPut, "/", h(c.HandleGroupUpdate))
			r.Method(http.MethodDelete, "/", h(c.HandleGroupDelete))
			r.Method(http.MethodDelete, "/members/{user_id}", h(c.HandleGroupMemberRemove))
			r.Method(http.MethodPost, "/invitations", h(c.HandleInvitationCreate))
			r.Method(http.MethodDelete, "/invitations/{id}", h(c.HandleInvitationDelete))
		})
	})

	r.Route("/entities", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(chains.User)
			r.Method(http.MethodGet, "/", h(c.HandleEntitiesList))
			r.Method(http.MethodPost, "/", h(c.HandleEntityCreate))
			r.Method(http.MethodGet, "/tree", h(c.HandleEntityTree))
			r.Method(http.MethodGet, "/fields", h(c.HandleEntityFields))
			r.Method(http.MethodGet, "/fields/values", h(c.HandleEntityFieldValues))
			if c.Transfer != nil {
				r.Method(http.MethodPost, "/import", h(c.HandleEntitiesImport))
				r.Method(http.MethodGet, "/export", h(c.HandleEntitiesExport))
			}
			r.Route("/{id}", func(r chi.Router) {
				r.Method(http.MethodGet, "/", h(c.HandleEntityGet))
				r.Method(http.MethodPut, "/", h(c.HandleEntityUpdate))
				r.Method(http.MethodPatch, "/", h(c.HandleEntityPatch))
				r.Method(http.MethodDelete, "/", h(c.HandleEntityDelete))
				r.Method(http.MethodPost, "/duplicate", h(c.HandleEntityDuplicate))
				r.Method(http.MethodGet, "/path", h(c.HandleEntityPath))
				r.Method(http.MethodGet, "/maintenance", h(c.HandleEntityMaintenanceList))
				r.Method(http.MethodPost, "/maintenance", h(c.HandleEntityMaintenanceCreate))
				if c.Attachments != nil {
					r.Method(http.MethodPost, "/attachments", h(c.HandleAttachmentUpload))
					r.Method(http.MethodPost, "/attachments/external", h(c.HandleAttachmentExternal))
					r.Method(http.MethodPut, "/attachments/{attachment_id}", h(c.HandleAttachmentUpdate))
					r.Method(http.MethodDelete, "/attachments/{attachment_id}", h(c.HandleAttachmentDelete))
				}
			})
		})
		if c.Attachments != nil {
			// assetMW: admite también el token de rol attachments (<img src>).
			r.With(chains.Asset).Method(http.MethodGet, "/{id}/attachments/{attachment_id}", h(c.HandleAttachmentGet))
		}
	})

	r.Group(func(r chi.Router) {
		r.Use(chains.User)
		r.Method(http.MethodGet, "/assets/{id}", h(c.HandleAsset))

		r.Method(http.MethodGet, "/entity-types", h(c.HandleEntityTypesList))
		r.Method(http.MethodPost, "/entity-types", h(c.HandleEntityTypeCreate))
		r.Method(http.MethodPut, "/entity-types/{id}", h(c.HandleEntityTypeUpdate))
		r.Method(http.MethodDelete, "/entity-types/{id}", h(c.HandleEntityTypeDelete))

		r.Method(http.MethodGet, "/tags", h(c.HandleTagsList))
		r.Method(http.MethodPost, "/tags", h(c.HandleTagCreate))
		r.Method(http.MethodGet, "/tags/{id}", h(c.HandleTagGet))
		r.Method(http.MethodPut, "/tags/{id}", h(c.HandleTagUpdate))
		r.Method(http.MethodDelete, "/tags/{id}", h(c.HandleTagDelete))

		r.Method(http.MethodGet, "/templates", h(c.HandleTemplatesList))
		r.Method(http.MethodPost, "/templates", h(c.HandleTemplateCreate))
		r.Method(http.MethodGet, "/templates/{id}", h(c.HandleTemplateGet))
		r.Method(http.MethodPut, "/templates/{id}", h(c.HandleTemplateUpdate))
		r.Method(http.MethodDelete, "/templates/{id}", h(c.HandleTemplateDelete))
		r.Method(http.MethodPost, "/templates/{id}/create-item", h(c.HandleTemplateCreateItem))

		r.Method(http.MethodGet, "/maintenance", h(c.HandleMaintenanceList))
		r.Method(http.MethodPut, "/maintenance/{id}", h(c.HandleMaintenanceUpdate))
		r.Method(http.MethodDelete, "/maintenance/{id}", h(c.HandleMaintenanceDelete))
	})
}

// mountPhase5 monta backups, reportes, acciones y notifiers (secciones 4.3 C
// y G). Las rutas solo se montan si el controlador tiene su caso de uso.
func mountPhase5(r chi.Router, chains Chains, c *v1.Controller, notifierTestLimiter func(http.Handler) http.Handler) {
	h := v1.H
	if c.Transfer != nil {
		r.Route("/group", func(r chi.Router) {
			r.Use(chains.User)
			r.Method(http.MethodPost, "/exports", h(c.HandleExportCreate))
			r.Method(http.MethodGet, "/exports", h(c.HandleExportsList))
			r.Method(http.MethodGet, "/exports/{id}", h(c.HandleExportGet))
			r.Method(http.MethodGet, "/exports/{id}/download", h(c.HandleExportDownload))
			r.Method(http.MethodDelete, "/exports/{id}", h(c.HandleExportDelete))
			// Propietario comprobado en el handler y en el caso de uso.
			r.Method(http.MethodPost, "/import", h(c.HandleGroupImport))
		})
		r.With(chains.User).Method(http.MethodGet, "/reporting/bill-of-materials", h(c.HandleBillOfMaterials))
	}
	if c.Actions != nil {
		r.Route("/actions", func(r chi.Router) {
			r.Group(func(r chi.Router) {
				r.Use(chains.User)
				r.Method(http.MethodPost, "/ensure-asset-ids", h(c.HandleActionEnsureAssetIDs))
				r.Method(http.MethodPost, "/zero-item-time-fields", h(c.HandleActionZeroTimeFields))
				r.Method(http.MethodPost, "/ensure-import-refs", h(c.HandleActionEnsureImportRefs))
				r.Method(http.MethodPost, "/set-primary-photos", h(c.HandleActionSetPrimaryPhotos))
				r.Method(http.MethodPost, "/create-missing-thumbnails", h(c.HandleActionCreateMissingThumbnails))
			})
			r.With(chains.Owner).Method(http.MethodPost, "/wipe-inventory", h(c.HandleActionWipeInventory))
		})
	}
	r.Route("/notifiers", func(r chi.Router) {
		r.Use(chains.User)
		r.Method(http.MethodGet, "/", h(c.HandleNotifiersList))
		r.Method(http.MethodPost, "/", h(c.HandleNotifierCreate))
		r.With(notifierTestLimiter).Method(http.MethodPost, "/test", h(c.HandleNotifierTest))
		r.Method(http.MethodPut, "/{id}", h(c.HandleNotifierUpdate))
		r.Method(http.MethodDelete, "/{id}", h(c.HandleNotifierDelete))
	})
}

// mountPhase6 monta etiquetas, QR, IA, códigos de barras e iconos (secciones
// 4.3 F y G). Las imágenes que se incrustan con <img src> (etiqueta rápida,
// QR e iconos) usan assetMW; el resto, userMW.
func mountPhase6(r chi.Router, chains Chains, c *v1.Controller, aiLimiter func(http.Handler) http.Handler) {
	h := v1.H
	if c.Labels != nil {
		r.Route("/label-templates", func(r chi.Router) {
			r.Use(chains.User)
			r.Method(http.MethodGet, "/", h(c.HandleLabelTemplatesList))
			r.Method(http.MethodPost, "/", h(c.HandleLabelTemplateCreate))
			r.Method(http.MethodGet, "/presets", h(c.HandleLabelPresets))
			r.Method(http.MethodGet, "/barcode-formats", h(c.HandleBarcodeFormats))
			r.Route("/{id}", func(r chi.Router) {
				r.Method(http.MethodGet, "/", h(c.HandleLabelTemplateGet))
				r.Method(http.MethodPut, "/", h(c.HandleLabelTemplateUpdate))
				r.Method(http.MethodDelete, "/", h(c.HandleLabelTemplateDelete))
				r.Method(http.MethodPost, "/duplicate", h(c.HandleLabelTemplateDuplicate))
				r.Method(http.MethodGet, "/preview", h(c.HandleLabelPreview))
				r.Method(http.MethodPost, "/render", h(c.HandleLabelRender))
				r.Method(http.MethodPost, "/render-locations", h(c.HandleLabelRenderLocations))
				r.Method(http.MethodPost, "/render-assets", h(c.HandleLabelRenderAssets))
				r.Method(http.MethodPost, "/print", h(c.HandleLabelPrint))
				r.Method(http.MethodPost, "/print-locations", h(c.HandleLabelPrintLocations))
			})
		})
		r.With(chains.Asset).Method(http.MethodGet, "/labelmaker/{kind}/{id}", h(c.HandleQuickLabel))
		r.With(chains.Asset).Method(http.MethodGet, "/qrcode", h(c.HandleQRCode))
	}
	if c.Products != nil {
		r.Route("/products", func(r chi.Router) {
			r.Use(chains.User)
			r.Method(http.MethodGet, "/search-from-barcode", h(c.HandleBarcodeSearch))
			r.With(aiLimiter).Method(http.MethodPost, "/image-search", h(c.HandleImageSearch))
			r.With(aiLimiter).Method(http.MethodPost, "/ai-lookup", h(c.HandleAILookup))
			r.With(aiLimiter).Method(http.MethodPost, "/picture-lookup", h(c.HandlePictureLookup))
		})
		r.With(chains.User).Method(http.MethodPost, "/location-icons", h(c.HandleLocationIconCreate))
		r.With(chains.Asset).Method(http.MethodGet, "/location-icons/{file}", h(c.HandleLocationIconGet))
	}
}
