// Package mid contiene el middleware HTTP de BravoHome (sección 4.2):
// mwAuthToken, mwTenant, mwRoles, mwGroupOwner, SecurityHeaders, limitadores
// de tasa, límites de tamaño, IP de cliente y registro de peticiones.
package mid

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Nombres de cookies y cabeceras (no son secretos).
//
//nolint:gosec // G101: nombres de cookie, no credenciales.
const (
	CookieToken           = "bh.auth.token"
	CookieRemember        = "bh.auth.remember"
	CookieSession         = "bh.auth.session"
	CookieAttachmentToken = "bh.auth.attachment_token"
	HeaderTenant          = "X-Tenant"
	WSProtocolAuth        = "bh-auth"
	QueryAccessToken      = "access_token"
)

// Auth construye mwAuthToken y mwTenant sobre el SessionResolver.
type Auth struct {
	Sessions in.SessionResolver
}

// TokenOptions ajusta mwAuthToken por ruta.
type TokenOptions struct {
	// AllowQuerySession admite tokens de sesión con rol user en
	// ?access_token (mwAllowQuerySessionToken, solo /v1/ws/events).
	AllowQuerySession bool
}

// credential es un token extraído y su origen.
type credential struct {
	value  string
	source web.TokenSource
}

// extract aplica el orden de la sección 4.2: cookie (con bh.auth.remember),
// Authorization Bearer, Sec-WebSocket-Protocol "bh-auth, <token>" y
// ?access_token. Se usa la primera fuente presente.
func extract(r *http.Request) (credential, bool) {
	if c, err := r.Cookie(CookieToken); err == nil && c.Value != "" {
		if _, err := r.Cookie(CookieRemember); err == nil {
			return credential{c.Value, web.SourceCookie}, true
		}
	}
	if h := r.Header.Get("Authorization"); h != "" {
		scheme, token, ok := strings.Cut(h, " ")
		if ok && strings.EqualFold(scheme, "Bearer") && strings.TrimSpace(token) != "" {
			return credential{strings.TrimSpace(token), web.SourceBearer}, true
		}
		return credential{"", web.SourceBearer}, true // cabecera mal formada: 401
	}
	if h := r.Header.Get("Sec-WebSocket-Protocol"); h != "" {
		parts := strings.Split(h, ",")
		if len(parts) >= 2 && strings.TrimSpace(parts[0]) == WSProtocolAuth {
			return credential{strings.TrimSpace(parts[1]), web.SourceWebSocket}, true
		}
	}
	if t := r.URL.Query().Get(QueryAccessToken); t != "" {
		return credential{t, web.SourceQuery}, true
	}
	return credential{}, false
}

// Token es mwAuthToken. Las API keys "bh_" solo se aceptan en
// Authorization: Bearer; en cookie, subprotocolo WebSocket o query se
// rechazan (MITRE T1550.001). En query solo se aceptan tokens de rol
// attachments salvo con AllowQuerySession.
func (a *Auth) Token(opts TokenOptions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cred, ok := extract(r)
			if !ok || cred.value == "" {
				web.Error(w, r, domain.ErrUnauthorized)
				return
			}
			var (
				p   in.Principal
				err error
			)
			switch {
			case identity.LooksLikeAPIKey(cred.value) && cred.source != web.SourceBearer:
				err = domain.ErrUnauthorized
			case identity.LooksLikeAPIKey(cred.value):
				p, err = a.Sessions.ResolveAPIKey(r.Context(), cred.value)
			default:
				p, err = a.Sessions.ResolveSession(r.Context(), cred.value)
			}
			if err != nil {
				web.Error(w, r, err)
				return
			}
			if cred.source == web.SourceQuery && p.TokenRole != vo.AuthRoleAttachments && !opts.AllowQuerySession {
				web.Error(w, r, domain.ErrUnauthorized)
				return
			}
			if cred.source == web.SourceCookie && !sameOrigin(r) {
				// Defensa CSRF adicional a SameSite=Lax para métodos que modifican.
				web.Error(w, r, domain.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r.WithContext(web.WithAuth(r.Context(), web.Auth{Principal: p, Source: cred.source})))
		})
	}
}

// sameOrigin comprueba Origin (o Referer) en métodos no seguros con
// autenticación por cookie. Sin cabeceras (clientes no navegador) se acepta.
func sameOrigin(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		origin = r.Header.Get("Referer")
	}
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, PublicHost(r))
}

// PublicHost es el host con el que el navegador ve la aplicación: el de
// X-Forwarded-Host si la petición llega de un proxy de confianza (sidecar,
// ADR-018) y, si no, el Host de la petición.
func PublicHost(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-Host"); fwd != "" && TrustedProxy(r) {
		return fwd
	}
	return r.Host
}

// Tenant es mwTenant: resuelve la colección (X-Tenant, ?tenant o la de por
// defecto) y comprueba la pertenencia del usuario.
func (a *Auth) Tenant(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cred, ok := web.AuthFrom(r.Context())
		if !ok {
			web.Error(w, r, domain.ErrUnauthorized)
			return
		}
		raw := r.Header.Get(HeaderTenant)
		if raw == "" {
			raw = r.URL.Query().Get("tenant")
		}
		var requested *vo.ID
		if raw != "" {
			id, err := vo.ParseID(raw)
			if err != nil || id.IsZero() {
				web.Error(w, r, domain.NewValidation("tenant", "must be a UUID"))
				return
			}
			requested = &id
		}
		actor, err := a.Sessions.ResolveTenant(r.Context(), cred.Principal, requested)
		if err != nil {
			web.Error(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(web.WithActor(r.Context(), actor)))
	})
}

// Roles es mwRoles(OR, roles...): el token debe conceder alguno de los roles.
func Roles(roles ...vo.AuthRole) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cred, ok := web.AuthFrom(r.Context())
			if !ok {
				web.Error(w, r, domain.ErrUnauthorized)
				return
			}
			tok := identity.AuthToken{Role: cred.Principal.TokenRole}
			for _, role := range roles {
				if tok.Allows(role) {
					next.ServeHTTP(w, r)
					return
				}
			}
			web.Error(w, r, domain.ErrForbidden)
		})
	}
}

// GroupOwner es mwGroupOwner: exige rol owner en la colección resuelta. Los
// casos de uso lo vuelven a comprobar (defensa en profundidad).
func GroupOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := web.ActorFrom(r.Context())
		if !ok {
			web.Error(w, r, domain.ErrUnauthorized)
			return
		}
		if err := actor.RequireOwner(); err != nil {
			web.Error(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}
