// Package web reúne las utilidades HTTP comunes a middleware y controladores:
// formato de error uniforme, decodificación JSON estricta (anti-BOPLA),
// validación de peticiones y el contexto de autenticación.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/usecases"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// ErrorBody es el formato de error uniforme:
// { "error": "mensaje", "fields"?: { "campo": "motivo" } }.
type ErrorBody struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

// StatusError fuerza un código HTTP concreto con un mensaje público.
type StatusError struct {
	Status     int
	Message    string
	RetryAfter time.Duration
}

func (e *StatusError) Error() string { return e.Message }

// NewStatusError crea un StatusError.
func NewStatusError(status int, msg string) *StatusError {
	return &StatusError{Status: status, Message: msg}
}

// TooManyRequests crea un 429 con Retry-After.
func TooManyRequests(retry time.Duration) *StatusError {
	return &StatusError{Status: http.StatusTooManyRequests, Message: "too many requests", RetryAfter: retry}
}

// Status traduce un error a su código HTTP y cuerpo público. Los errores
// desconocidos son 500 sin detalles (el detalle va al log).
func Status(err error) (int, ErrorBody) {
	var (
		se *StatusError
		ve *domain.ValidationError
		mb *http.MaxBytesError
	)
	switch {
	case errors.As(err, &se):
		return se.Status, ErrorBody{Error: se.Message}
	case errors.As(err, &mb), errors.Is(err, out.ErrTooLarge):
		return http.StatusRequestEntityTooLarge, ErrorBody{Error: "request body too large"}
	case errors.As(err, &ve):
		return http.StatusBadRequest, ErrorBody{Error: "validation failed", Fields: ve.Fields}
	case errors.Is(err, domain.ErrValidation):
		return http.StatusBadRequest, ErrorBody{Error: "validation failed"}
	case errors.Is(err, domain.ErrUnauthorized):
		return http.StatusUnauthorized, ErrorBody{Error: "unauthorized"}
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden, ErrorBody{Error: "forbidden"}
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, ErrorBody{Error: "not found"}
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict, ErrorBody{Error: "conflict"}
	case errors.Is(err, usecases.ErrOIDCUnavailable):
		return http.StatusServiceUnavailable, ErrorBody{Error: "oidc is not available"}
	case errors.Is(err, usecases.ErrDeliveryFailed):
		return http.StatusBadGateway, ErrorBody{Error: "notification could not be delivered"}
	case errors.Is(err, out.ErrNoMatch):
		return http.StatusUnprocessableEntity, ErrorBody{Error: "no match found"}
	case errors.Is(err, usecases.ErrPrintFailed):
		return http.StatusBadGateway, ErrorBody{Error: "label could not be printed"}
	case errors.Is(err, out.ErrUpstream):
		return http.StatusBadGateway, ErrorBody{Error: "upstream service failed"}
	case errors.Is(err, usecases.ErrFeatureUnavailable):
		return http.StatusServiceUnavailable, ErrorBody{Error: "feature is not available"}
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusServiceUnavailable, ErrorBody{Error: "service unavailable"}
	}
	return http.StatusInternalServerError, ErrorBody{Error: "internal server error"}
}

// Error escribe err con el formato uniforme y registra los 5xx.
func Error(w http.ResponseWriter, r *http.Request, err error) {
	status, body := Status(err)
	var se *StatusError
	if errors.As(err, &se) && se.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(se.RetryAfter.Seconds()))))
	}
	if status >= 500 {
		zerolog.Ctx(r.Context()).Error().Err(err).Str("path", r.URL.Path).Msg("request failed")
	}
	JSON(w, status, body)
}

// JSON escribe v como JSON con el código indicado.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// NoContent responde 204.
func NoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// Decode lee un único objeto JSON en dst, rechazando campos desconocidos
// (OWASP API3 BOPLA / mass assignment), tipos de contenido distintos de JSON
// y datos tras el objeto; después valida las etiquetas validate.
func Decode(r *http.Request, dst any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" {
		mt, _, err := mime.ParseMediaType(ct)
		if err != nil || mt != "application/json" {
			return NewStatusError(http.StatusUnsupportedMediaType, "content type must be application/json")
		}
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			return err
		}
		if errors.Is(err, io.EOF) {
			return domain.NewValidation("body", "is required")
		}
		// Value objects (vo.ID, vo.DateOnly, vo.AssetID) validan al decodificar.
		var ve *domain.ValidationError
		if errors.As(err, &ve) {
			return ve
		}
		var ute *json.UnmarshalTypeError
		if errors.As(err, &ute) && ute.Field != "" {
			return domain.NewValidation(ute.Field, "has an invalid type")
		}
		if field, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return domain.NewValidation(strings.Trim(field, `"`), "is not allowed")
		}
		return domain.NewValidation("body", "must be valid JSON")
	}
	if dec.More() {
		return domain.NewValidation("body", "must contain a single JSON object")
	}
	return Validate(dst)
}

var (
	validateOnce sync.Once
	validate     *validator.Validate
)

func validatorInstance() *validator.Validate {
	validateOnce.Do(func() {
		validate = validator.New(validator.WithRequiredStructEnabled())
		validate.RegisterTagNameFunc(func(f reflect.StructField) string {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" {
				return ""
			}
			return name
		})
	})
	return validate
}

// Validate aplica las etiquetas validate de validator/v10 y devuelve un
// domain.ValidationError con los campos en su nombre JSON.
func Validate(v any) error {
	err := validatorInstance().Struct(v)
	if err == nil {
		return nil
	}
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		return domain.NewValidation("body", "is invalid")
	}
	var dv domain.Validator
	for _, fe := range verrs {
		dv.Add(fe.Field(), reason(fe))
	}
	return dv.Err()
}

func reason(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "max":
		return fmt.Sprintf("must be at most %s characters", fe.Param())
	case "min":
		return fmt.Sprintf("must be at least %s characters", fe.Param())
	case "email":
		return "is not a valid address"
	case "uuid":
		return "must be a UUID"
	}
	return "is invalid"
}

// --- Contexto de autenticación ----------------------------------------------

type principalKey struct{}
type actorKey struct{}

// TokenSource indica de dónde se extrajo la credencial.
type TokenSource string

// Fuentes de credenciales, en el orden de mwAuthToken.
const (
	SourceCookie    TokenSource = "cookie"
	SourceBearer    TokenSource = "bearer"
	SourceWebSocket TokenSource = "websocket"
	SourceQuery     TokenSource = "query"
)

// Auth es la credencial resuelta por mwAuthToken.
type Auth struct {
	Principal in.Principal
	Source    TokenSource
}

// WithAuth guarda la credencial en el contexto.
func WithAuth(ctx context.Context, a Auth) context.Context {
	return context.WithValue(ctx, principalKey{}, a)
}

// AuthFrom devuelve la credencial del contexto.
func AuthFrom(ctx context.Context) (Auth, bool) {
	a, ok := ctx.Value(principalKey{}).(Auth)
	return a, ok
}

// WithActor guarda el actor resuelto por mwTenant.
func WithActor(ctx context.Context, a dto.Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFrom devuelve el actor; ok es falso si la ruta no pasó por mwTenant.
func ActorFrom(ctx context.Context) (dto.Actor, bool) {
	a, ok := ctx.Value(actorKey{}).(dto.Actor)
	return a, ok
}
