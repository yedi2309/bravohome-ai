// Package v1 contiene los controladores HTTP de /api/v1. Solo dependen de
// los puertos de entrada (casos de uso) y de los DTOs; nunca de
// repositorios, Ent ni SQL (ADR-002).
package v1

import (
	"net/http"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/mid"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// StatusInfo son los datos públicos de GET /api/v1/status.
type StatusInfo struct {
	Version           string
	Commit            string
	BuildTime         string
	Demo              bool
	AllowRegistration bool
	LabelPrinting     bool
	OIDCEnabled       bool
	OIDCButtonText    string
	OIDCAutoRedirect  bool
	AllowLocalLogin   bool
	Telemetry         bool
}

// Controller agrupa los controladores v1.
type Controller struct {
	Auth        in.AuthUseCase
	Users       in.UserUseCase
	Groups      in.GroupUseCase
	Entities    in.EntityUseCase
	Taxonomy    in.TaxonomyUseCase
	Maintenance in.MaintenanceUseCase
	Attachments in.AttachmentUseCase
	Transfer    in.TransferUseCase
	Actions     in.ActionsUseCase
	Labels      in.LabelUseCase
	Products    in.ProductUseCase
	// AISettings gestiona las claves de IA externas del usuario (ADR-021).
	AISettings in.AISettingsUseCase

	// MaxParseMemory es BRAVOHOME_WEB_MAX_PARSE_MEMORY en bytes.
	MaxParseMemory int64

	Status StatusInfo
	// OIDCStateExpiry es la vida de las cookies state/nonce/verifier.
	OIDCStateExpiry time.Duration
}

// actor obtiene el actor resuelto por mwTenant.
func actor(r *http.Request) (dto.Actor, error) {
	a, ok := web.ActorFrom(r.Context())
	if !ok {
		return dto.Actor{}, domain.ErrUnauthorized
	}
	return a, nil
}

// handler adapta una función que devuelve error al formato uniforme.
type handler func(w http.ResponseWriter, r *http.Request) error

func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := h(w, r); err != nil {
		web.Error(w, r, err)
	}
}

// H convierte un handler con error en http.Handler.
func H(f func(w http.ResponseWriter, r *http.Request) error) http.Handler { return handler(f) }

// secure indica si las cookies deben llevar el atributo Secure.
func secure(r *http.Request) bool { return mid.IsHTTPS(r) }

// APISummary es la respuesta de GET /api/v1/status.
type APISummary struct {
	Title             string        `json:"title"`
	Build             BuildInfo     `json:"build"`
	Latest            LatestVersion `json:"latest"`
	Demo              bool          `json:"demo"`
	AllowRegistration bool          `json:"allowRegistration"`
	LabelPrinting     bool          `json:"labelPrinting"`
	OIDC              OIDCStatus    `json:"oidc"`
	Telemetry         Telemetry     `json:"telemetry"`
}

// BuildInfo describe el binario.
type BuildInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildTime string `json:"buildTime"`
}

// LatestVersion es la última versión publicada (comprobación opcional).
type LatestVersion struct {
	Version string `json:"version"`
	Date    string `json:"date"`
}

// OIDCStatus describe el login OIDC para la pantalla de acceso.
type OIDCStatus struct {
	Enabled      bool   `json:"enabled"`
	ButtonText   string `json:"buttonText"`
	AutoRedirect bool   `json:"autoRedirect"`
	AllowLocal   bool   `json:"allowLocal"`
}

// Telemetry indica si el proxy OTLP del navegador está activo.
type Telemetry struct {
	Enabled bool `json:"enabled"`
}

// HandleStatus godoc
//
//	@Summary	Estado público de la instancia
//	@Tags		Base
//	@Produce	json
//	@Success	200	{object}	APISummary
//	@Router		/v1/status [get]
func (c *Controller) HandleStatus(w http.ResponseWriter, _ *http.Request) error {
	s := c.Status
	web.JSON(w, http.StatusOK, APISummary{
		Title:             "BravoHome",
		Build:             BuildInfo{Version: s.Version, Commit: s.Commit, BuildTime: s.BuildTime},
		Demo:              s.Demo,
		AllowRegistration: s.AllowRegistration,
		LabelPrinting:     s.LabelPrinting,
		OIDC:              OIDCStatus{Enabled: s.OIDCEnabled, ButtonText: s.OIDCButtonText, AutoRedirect: s.OIDCAutoRedirect, AllowLocal: s.AllowLocalLogin},
		Telemetry:         Telemetry{Enabled: s.Telemetry},
	})
	return nil
}
