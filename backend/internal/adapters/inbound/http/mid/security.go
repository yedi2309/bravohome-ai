package mid

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
)

// --- IP de cliente y proxy de confianza ---------------------------------------

type clientKey struct{}

type clientInfo struct {
	ip      string
	https   bool
	trusted bool
}

// ClientInfo calcula la IP real y si la conexión es HTTPS. Solo si
// trustProxy (BRAVOHOME_OPTIONS_TRUST_PROXY) se leen X-Forwarded-For y
// X-Forwarded-Proto; se toma la entrada más a la derecha de XFF, la que
// añadió el proxy, porque las anteriores las controla el cliente.
func ClientInfo(trustProxy bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			info := clientInfo{ip: remoteIP(r.RemoteAddr), https: r.TLS != nil, trusted: trustProxy}
			if trustProxy {
				if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
					parts := strings.Split(xff, ",")
					if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
						info.ip = ip.String()
					}
				} else if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); ip != nil {
					info.ip = ip.String()
				}
				if strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
					info.https = true
				}
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientKey{}, info)))
		})
	}
}

func remoteIP(addr string) string {
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}

func info(r *http.Request) clientInfo {
	if i, ok := r.Context().Value(clientKey{}).(clientInfo); ok {
		return i
	}
	return clientInfo{ip: remoteIP(r.RemoteAddr), https: r.TLS != nil}
}

// ClientIP devuelve la IP del cliente.
func ClientIP(r *http.Request) string { return info(r).ip }

// IsHTTPS indica si el cliente llegó por HTTPS (directo o vía proxy de confianza).
func IsHTTPS(r *http.Request) bool { return info(r).https }

// TrustedProxy indica si se confía en las cabeceras X-Forwarded-*.
func TrustedProxy(r *http.Request) bool { return info(r).trusted }

// --- Cabeceras de seguridad -----------------------------------------------------

// permissionsPolicy deshabilita APIs del navegador salvo cámara (escáner) y
// Bluetooth (impresora BLE) en el propio origen.
const permissionsPolicy = "accelerometer=(), autoplay=(), camera=(self), display-capture=(), " +
	"geolocation=(), gyroscope=(), magnetometer=(), microphone=(), midi=(), payment=(), " +
	"usb=(), serial=(), bluetooth=(self), interest-cohort=()"

// SecurityHeaders aplica las cabeceras de la sección 4.2 (OWASP A05).
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cross-Origin-Embedder-Policy", "require-corp")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-site")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Permitted-Cross-Domain-Policies", "none")
		h.Set("Permissions-Policy", permissionsPolicy)
		if IsHTTPS(r) {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// APIHeaders añade a las respuestas JSON una CSP que no permite cargar nada
// y desactiva la caché (respuestas con datos personales).
func APIHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; sandbox")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// --- Límite de tamaño del cuerpo ----------------------------------------------

// MaxBodySize limita el cuerpo a def bytes salvo en las rutas de overrides
// (ruta exacta -> límite), p. ej. POST /api/v1/group/import (OWASP API4).
func MaxBodySize(def int64, overrides map[string]int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limit := def
			if l, ok := overrides[r.URL.Path]; ok {
				limit = l
			}
			if r.ContentLength > limit {
				web.Error(w, r, web.NewStatusError(http.StatusRequestEntityTooLarge, "request body too large"))
				return
			}
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// --- Registro y recuperación ----------------------------------------------------

// Logger registra cada petición sin la query string (puede contener
// access_token) ni cabeceras.
func Logger(base zerolog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			l := base.With().Str("req_id", middleware.GetReqID(r.Context())).Logger()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r.WithContext(l.WithContext(r.Context())))
			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}
			ev := l.Info()
			if status >= 500 {
				ev = l.Error()
			}
			ev.Str("method", r.Method).Str("path", r.URL.Path).Int("status", status).
				Str("ip", ClientIP(r)).Dur("duration", time.Since(start)).Msg("http")
		})
	}
}

// Recoverer convierte un pánico en un 500 con el formato uniforme.
func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() { //nolint:contextcheck // recover no admite contexto; se usa el de la petición.
			if rec := recover(); rec != nil {
				if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(rec)
				}
				zerolog.Ctx(r.Context()).Error().Interface("panic", rec).Str("path", r.URL.Path).Msg("panic")
				web.JSON(w, http.StatusInternalServerError, web.ErrorBody{Error: "internal server error"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
