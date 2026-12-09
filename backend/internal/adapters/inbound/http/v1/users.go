package v1

import (
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/mid"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Cookies temporales del flujo OIDC.
const (
	cookieOIDCState    = "oidc_state"
	cookieOIDCNonce    = "oidc_nonce"
	cookieOIDCVerifier = "oidc_pkce_verifier"
	oidcCookiePath     = "/api/v1/users/login/oidc"
)

// --- Peticiones y respuestas -------------------------------------------------

// RegisterRequest es el cuerpo de POST /users/register.
type RegisterRequest struct {
	Token    string `json:"token" validate:"max=512"`
	Name     string `json:"name" validate:"required,max=255"`
	Email    string `json:"email" validate:"required,max=254"`
	Password string `json:"password" validate:"required,max=1024"`
}

// LoginRequest es el cuerpo de POST /users/login.
type LoginRequest struct {
	Username     string `json:"username" validate:"required,max=254"`
	Password     string `json:"password" validate:"required,max=1024"`
	StayLoggedIn bool   `json:"stayLoggedIn"`
}

// TokenResponse devuelve los tokens de sesión.
type TokenResponse struct {
	Token           string    `json:"token"`
	AttachmentToken string    `json:"attachmentToken"`
	ExpiresAt       time.Time `json:"expiresAt"`
}

// ForgotPasswordRequest es el cuerpo de POST /users/forgot-password.
type ForgotPasswordRequest struct {
	Email string `json:"email" validate:"required,max=254"`
}

// ResetPasswordRequest es el cuerpo de POST /users/reset-password.
type ResetPasswordRequest struct {
	Token    string `json:"token" validate:"required,min=20,max=512"`
	Password string `json:"password" validate:"required,max=1024"`
}

// UserResponse es el perfil del usuario autenticado.
type UserResponse struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Email          string    `json:"email"`
	IsSuperuser    bool      `json:"isSuperuser"`
	IsOIDC         bool      `json:"oidc"`
	DefaultGroupID *string   `json:"defaultGroupId"`
	GroupIDs       []string  `json:"groupIds"`
	CreatedAt      time.Time `json:"createdAt"`
}

// UpdateUserRequest es el cuerpo de PUT /users/self.
type UpdateUserRequest struct {
	Name           string  `json:"name" validate:"required,max=255"`
	Email          string  `json:"email" validate:"required,max=254"`
	DefaultGroupID *string `json:"defaultGroupId" validate:"omitempty,uuid"`
}

// ChangePasswordRequest es el cuerpo de PUT /users/self/change-password.
type ChangePasswordRequest struct {
	Current string `json:"current" validate:"required,max=1024"`
	New     string `json:"new" validate:"required,max=1024"`
}

// APIKeyRequest es el cuerpo de POST /users/self/api-keys.
type APIKeyRequest struct {
	Name      string     `json:"name" validate:"required,max=255"`
	ExpiresAt *time.Time `json:"expiresAt"`
}

// APIKeyResponse describe una API key sin secreto.
type APIKeyResponse struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	ExpiresAt  *time.Time `json:"expiresAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

// APIKeyCreatedResponse incluye el token "bh_..." una única vez.
type APIKeyCreatedResponse struct {
	APIKeyResponse
	Token string `json:"token"`
}

// --- Cookies -----------------------------------------------------------------

// setSessionCookies emite las cookies de sesión. bh.auth.token es HttpOnly;
// bh.auth.session y bh.auth.attachment_token son legibles por la SPA (el
// segundo solo concede descargas de adjuntos). Sin "mantener sesión" son
// cookies de sesión del navegador.
func setSessionCookies(w http.ResponseWriter, r *http.Request, t dto.SessionTokens, remember bool) {
	var exp time.Time
	if remember {
		exp = t.ExpiresAt
	}
	mk := func(name, value string, httpOnly bool) *http.Cookie {
		// Secure depende de HTTPS (secure(r)); HttpOnly es falso solo en las cookies que la SPA debe leer (ADR-012).
		// nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure, go.lang.security.audit.net.cookie-missing-httponly.cookie-missing-httponly
		return &http.Cookie{ //nolint:gosec // G124: ver comentario anterior.
			Name: name, Value: value, Path: "/", Expires: exp, HttpOnly: httpOnly,
			Secure: secure(r), SameSite: http.SameSiteLaxMode,
		}
	}
	rememberVal := "false"
	if remember {
		rememberVal = "true"
	}
	http.SetCookie(w, mk(mid.CookieToken, t.Token, true))
	http.SetCookie(w, mk(mid.CookieRemember, rememberVal, true))
	http.SetCookie(w, mk(mid.CookieSession, "true", false))
	http.SetCookie(w, mk(mid.CookieAttachmentToken, t.AttachmentToken, false))
}

func clearCookies(w http.ResponseWriter, r *http.Request, path string, names ...string) {
	for _, n := range names {
		// nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure -- Secure depende de HTTPS (secure(r)).
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure depende de HTTPS (detrás de proxy o directo).
			Name: n, Value: "", Path: path, MaxAge: -1, Expires: time.Unix(0, 0),
			HttpOnly: true, Secure: secure(r), SameSite: http.SameSiteLaxMode,
		})
	}
}

func clearSessionCookies(w http.ResponseWriter, r *http.Request) {
	clearCookies(w, r, "/", mid.CookieToken, mid.CookieRemember, mid.CookieSession, mid.CookieAttachmentToken)
}

func tokenResponse(t dto.SessionTokens) TokenResponse {
	return TokenResponse{Token: t.Token, AttachmentToken: t.AttachmentToken, ExpiresAt: t.ExpiresAt}
}

// --- Autenticación -----------------------------------------------------------

// HandleRegister godoc
//
//	@Summary	Registrar una cuenta local
//	@Tags		User
//	@Accept		json
//	@Param		payload	body	RegisterRequest	true	"Datos de registro"
//	@Success	204
//	@Failure	400	{object}	web.ErrorBody
//	@Failure	403	{object}	web.ErrorBody
//	@Failure	409	{object}	web.ErrorBody
//	@Failure	429	{object}	web.ErrorBody
//	@Router		/v1/users/register [post]
func (c *Controller) HandleRegister(w http.ResponseWriter, r *http.Request) error {
	var req RegisterRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	if err := c.Auth.Register(r.Context(), dto.RegisterCmd{
		InvitationToken: req.Token, Name: req.Name, Email: req.Email, Password: req.Password,
	}); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// HandleLogin godoc
//
//	@Summary	Iniciar sesión con email y contraseña
//	@Tags		Authentication
//	@Accept		json
//	@Produce	json
//	@Param		provider	query	string			false	"Solo local"
//	@Param		payload		body	LoginRequest	true	"Credenciales"
//	@Success	200	{object}	TokenResponse
//	@Failure	401	{object}	web.ErrorBody
//	@Failure	429	{object}	web.ErrorBody
//	@Router		/v1/users/login [post]
func (c *Controller) HandleLogin(w http.ResponseWriter, r *http.Request) error {
	if p := r.URL.Query().Get("provider"); p != "" && p != "local" {
		return domain.NewValidation("provider", "must be local")
	}
	var req LoginRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	t, err := c.Auth.Login(r.Context(), dto.LoginCmd{
		Username: req.Username, Password: req.Password, StayLoggedIn: req.StayLoggedIn,
		ClientIP: mid.ClientIP(r), UserAgent: r.UserAgent(),
	})
	if err != nil {
		return err
	}
	setSessionCookies(w, r, t, req.StayLoggedIn)
	web.JSON(w, http.StatusOK, tokenResponse(t))
	return nil
}

// HandleForgotPassword godoc
//
//	@Summary	Solicitar un enlace de restablecimiento (respuesta siempre 204)
//	@Tags		Authentication
//	@Accept		json
//	@Param		payload	body	ForgotPasswordRequest	true	"Email"
//	@Success	204
//	@Failure	403	{object}	web.ErrorBody
//	@Router		/v1/users/forgot-password [post]
func (c *Controller) HandleForgotPassword(w http.ResponseWriter, r *http.Request) error {
	var req ForgotPasswordRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	if err := c.Auth.ForgotPassword(r.Context(), dto.ForgotPasswordCmd{Email: req.Email}); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// HandleResetPassword godoc
//
//	@Summary	Fijar contraseña con un token y revocar todas las sesiones
//	@Tags		Authentication
//	@Accept		json
//	@Param		payload	body	ResetPasswordRequest	true	"Token y contraseña nueva"
//	@Success	204
//	@Failure	400	{object}	web.ErrorBody
//	@Router		/v1/users/reset-password [post]
func (c *Controller) HandleResetPassword(w http.ResponseWriter, r *http.Request) error {
	var req ResetPasswordRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	if err := c.Auth.ResetPassword(r.Context(), dto.ResetPasswordCmd{Token: req.Token, Password: req.Password}); err != nil {
		return err
	}
	clearSessionCookies(w, r)
	web.NoContent(w)
	return nil
}

// HandleOIDCLogin godoc
//
//	@Summary	Iniciar login OIDC (Authorization Code + PKCE S256)
//	@Tags		Authentication
//	@Success	302
//	@Failure	503	{object}	web.ErrorBody
//	@Router		/v1/users/login/oidc [get]
func (c *Controller) HandleOIDCLogin(w http.ResponseWriter, r *http.Request) error {
	start, err := c.Auth.StartOIDC(r.Context())
	if err != nil {
		return err
	}
	maxAge := int(c.OIDCStateExpiry.Seconds())
	if maxAge <= 0 {
		maxAge = 600
	}
	for name, value := range map[string]string{
		cookieOIDCState: start.State, cookieOIDCNonce: start.Nonce, cookieOIDCVerifier: start.PKCEVerifier,
	} {
		// nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure -- Secure depende de HTTPS (secure(r)).
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure depende de HTTPS (detrás de proxy o directo).
			Name: name, Value: value, Path: oidcCookiePath, MaxAge: maxAge,
			HttpOnly: true, Secure: secure(r), SameSite: http.SameSiteLaxMode,
		})
	}
	http.Redirect(w, r, start.RedirectURL, http.StatusFound)
	return nil
}

// HandleOIDCCallback godoc
//
//	@Summary	Callback OIDC: verifica state, nonce y PKCE y abre sesión
//	@Tags		Authentication
//	@Param		code	query	string	true	"Código de autorización"
//	@Param		state	query	string	true	"State"
//	@Success	302
//	@Router		/v1/users/login/oidc/callback [get]
func (c *Controller) HandleOIDCCallback(w http.ResponseWriter, r *http.Request) error {
	cookie := func(name string) string {
		if ck, err := r.Cookie(name); err == nil {
			return ck.Value
		}
		return ""
	}
	q := r.URL.Query()
	cmd := dto.OIDCCallbackCmd{
		Code: q.Get("code"), State: q.Get("state"), ExpectedState: cookie(cookieOIDCState),
		Nonce: cookie(cookieOIDCNonce), PKCEVerifier: cookie(cookieOIDCVerifier),
	}
	clearCookies(w, r, oidcCookiePath, cookieOIDCState, cookieOIDCNonce, cookieOIDCVerifier)
	if q.Get("error") != "" {
		http.Redirect(w, r, "/?oidc_error=provider", http.StatusFound)
		return nil
	}
	t, err := c.Auth.CompleteOIDC(r.Context(), cmd)
	if err != nil {
		status, _ := web.Status(err)
		// nosemgrep: go.lang.security.injection.open-redirect.open-redirect -- ruta relativa fija; el parámetro es un texto de estado HTTP escapado.
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape(http.StatusText(status)), http.StatusFound)
		// El 302 se cuenta como éxito en authLimiter; los fallos repetidos
		// quedan en la auditoría (auth.oidc.callback).
		return nil
	}
	setSessionCookies(w, r, t, true)
	http.Redirect(w, r, "/home", http.StatusFound)
	return nil
}

// HandleLogout godoc
//
//	@Summary	Cerrar la sesión actual
//	@Tags		Authentication
//	@Security	Bearer
//	@Success	204
//	@Failure	400	{object}	web.ErrorBody
//	@Router		/v1/users/logout [post]
func (c *Controller) HandleLogout(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	if err := c.Auth.Logout(r.Context(), a); err != nil {
		return err
	}
	clearSessionCookies(w, r)
	web.NoContent(w)
	return nil
}

// HandleLogoutAll godoc
//
//	@Summary	Cerrar todas las sesiones (conserva API keys)
//	@Tags		Authentication
//	@Security	Bearer
//	@Success	204
//	@Router		/v1/users/logout/all [post]
func (c *Controller) HandleLogoutAll(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	if err := c.Auth.LogoutAll(r.Context(), a); err != nil {
		return err
	}
	clearSessionCookies(w, r)
	web.NoContent(w)
	return nil
}

// HandleRefresh godoc
//
//	@Summary	Rotar el token de sesión
//	@Tags		Authentication
//	@Security	Bearer
//	@Produce	json
//	@Success	200	{object}	TokenResponse
//	@Router		/v1/users/refresh [get]
func (c *Controller) HandleRefresh(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	t, err := c.Auth.Refresh(r.Context(), a)
	if err != nil {
		return err
	}
	remember := false
	if ck, err := r.Cookie(mid.CookieRemember); err == nil && ck.Value == "true" {
		remember = true
	}
	setSessionCookies(w, r, t, remember)
	web.JSON(w, http.StatusOK, tokenResponse(t))
	return nil
}

// --- Perfil -------------------------------------------------------------------

func userResponse(u dto.UserOut) UserResponse {
	res := UserResponse{
		ID: u.ID.String(), Name: u.Name, Email: u.Email, IsSuperuser: u.IsSuperuser, IsOIDC: u.IsOIDC,
		GroupIDs: make([]string, len(u.GroupIDs)), CreatedAt: u.CreatedAt,
	}
	if u.DefaultGroupID != nil {
		s := u.DefaultGroupID.String()
		res.DefaultGroupID = &s
	}
	for i, g := range u.GroupIDs {
		res.GroupIDs[i] = g.String()
	}
	return res
}

// HandleSelf godoc
//
//	@Summary	Perfil del usuario autenticado
//	@Tags		User
//	@Security	Bearer
//	@Produce	json
//	@Success	200	{object}	UserResponse
//	@Router		/v1/users/self [get]
func (c *Controller) HandleSelf(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	u, err := c.Users.Self(r.Context(), a)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, userResponse(u))
	return nil
}

// HandleSelfUpdate godoc
//
//	@Summary	Actualizar el perfil
//	@Tags		User
//	@Security	Bearer
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		UpdateUserRequest	true	"Perfil"
//	@Success	200		{object}	UserResponse
//	@Router		/v1/users/self [put]
func (c *Controller) HandleSelfUpdate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req UpdateUserRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	cmd := dto.UpdateUserCmd{Name: req.Name, Email: req.Email}
	if req.DefaultGroupID != nil {
		id, err := vo.ParseID(*req.DefaultGroupID)
		if err != nil {
			return domain.NewValidation("defaultGroupId", "must be a UUID")
		}
		cmd.DefaultGroupID = &id
	}
	u, err := c.Users.Update(r.Context(), a, cmd)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, userResponse(u))
	return nil
}

// HandleSelfDelete godoc
//
//	@Summary	Eliminar la cuenta
//	@Tags		User
//	@Security	Bearer
//	@Success	204
//	@Router		/v1/users/self [delete]
func (c *Controller) HandleSelfDelete(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	if err := c.Users.Delete(r.Context(), a); err != nil {
		return err
	}
	clearSessionCookies(w, r)
	web.NoContent(w)
	return nil
}

// HandleChangePassword godoc
//
//	@Summary	Cambiar la contraseña (revoca las demás sesiones)
//	@Tags		User
//	@Security	Bearer
//	@Accept		json
//	@Param		payload	body	ChangePasswordRequest	true	"Contraseñas"
//	@Success	204
//	@Router		/v1/users/self/change-password [put]
func (c *Controller) HandleChangePassword(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req ChangePasswordRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	if err := c.Users.ChangePassword(r.Context(), a, dto.ChangePasswordCmd{Current: req.Current, New: req.New}); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// HandleGetSettings godoc
//
//	@Summary	Preferencias sincronizadas
//	@Tags		User
//	@Security	Bearer
//	@Produce	json
//	@Success	200	{object}	map[string]any
//	@Router		/v1/users/self/settings [get]
func (c *Controller) HandleGetSettings(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	raw, err := c.Users.Settings(r.Context(), a)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw) //nolint:gosec // G705: JSON validado al guardar, Content-Type JSON, nosniff y CSP sandbox.
	return nil
}

// HandlePutSettings godoc
//
//	@Summary	Guardar preferencias (objeto JSON, máx. 64 KiB)
//	@Tags		User
//	@Security	Bearer
//	@Accept		json
//	@Param		payload	body	map[string]any	true	"Preferencias"
//	@Success	204
//	@Failure	413	{object}	web.ErrorBody
//	@Router		/v1/users/self/settings [put]
func (c *Controller) HandlePutSettings(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, identity.MaxSettingsBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > identity.MaxSettingsBytes {
		return web.NewStatusError(http.StatusRequestEntityTooLarge, "settings exceed 64 KiB")
	}
	if err := c.Users.SaveSettings(r.Context(), a, raw); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	web.NoContent(w)
	return nil
}

// --- API keys -----------------------------------------------------------------

func apiKeyResponse(k dto.APIKeyOut) APIKeyResponse {
	return APIKeyResponse{ID: k.ID.String(), Name: k.Name, ExpiresAt: k.ExpiresAt, LastUsedAt: k.LastUsedAt, CreatedAt: k.CreatedAt}
}

// HandleListAPIKeys godoc
//
//	@Summary	Listar API keys
//	@Tags		User
//	@Security	Bearer
//	@Produce	json
//	@Success	200	{array}	APIKeyResponse
//	@Router		/v1/users/self/api-keys [get]
func (c *Controller) HandleListAPIKeys(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	keys, err := c.Users.ListAPIKeys(r.Context(), a)
	if err != nil {
		return err
	}
	res := make([]APIKeyResponse, len(keys))
	for i, k := range keys {
		res[i] = apiKeyResponse(k)
	}
	web.JSON(w, http.StatusOK, res)
	return nil
}

// HandleCreateAPIKey godoc
//
//	@Summary	Crear una API key (el token se muestra una sola vez)
//	@Tags		User
//	@Security	Bearer
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		APIKeyRequest	true	"Nombre y caducidad"
//	@Success	201		{object}	APIKeyCreatedResponse
//	@Router		/v1/users/self/api-keys [post]
func (c *Controller) HandleCreateAPIKey(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req APIKeyRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	k, err := c.Users.CreateAPIKey(r.Context(), a, dto.CreateAPIKeyCmd{Name: req.Name, ExpiresAt: req.ExpiresAt})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusCreated, APIKeyCreatedResponse{APIKeyResponse: apiKeyResponse(k.APIKeyOut), Token: k.Token})
	return nil
}

// HandleDeleteAPIKey godoc
//
//	@Summary	Revocar una API key
//	@Tags		User
//	@Security	Bearer
//	@Param		id	path	string	true	"ID de la API key"
//	@Success	204
//	@Router		/v1/users/self/api-keys/{id} [delete]
func (c *Controller) HandleDeleteAPIKey(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := vo.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		return domain.NewValidation("id", "must be a UUID")
	}
	if err := c.Users.RevokeAPIKey(r.Context(), a, id); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}
