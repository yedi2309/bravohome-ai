package security

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// OIDCOptions configuran el proveedor (BRAVOHOME_OIDC_*).
type OIDCOptions struct {
	Enabled            bool
	IssuerURL          string
	DiscoveryURL       string
	ClientID           string
	ClientSecret       string
	RedirectURL        string
	Scopes             []string
	AllowedGroups      []string
	GroupClaim         string
	EmailClaim         string
	NameClaim          string
	EmailVerifiedClaim string
	VerifyEmail        bool
	Timeout            time.Duration
	HTTPClient         *http.Client
}

// OIDCAdapter implementa out.OIDCProvider: Authorization Code + PKCE S256,
// state y nonce. El descubrimiento se hace de forma perezosa para que un IdP
// caído no impida arrancar el servidor.
type OIDCAdapter struct {
	opts OIDCOptions

	mu       sync.Mutex
	provider *oidc.Provider
	oauth    *oauth2.Config
}

var _ out.OIDCProvider = (*OIDCAdapter)(nil)

// NewOIDCAdapter crea el adaptador.
func NewOIDCAdapter(opts OIDCOptions) *OIDCAdapter {
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Second
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = &http.Client{Timeout: opts.Timeout}
	}
	if len(opts.Scopes) == 0 {
		opts.Scopes = []string{oidc.ScopeOpenID, "profile", "email"}
	}
	if !slices.Contains(opts.Scopes, oidc.ScopeOpenID) {
		opts.Scopes = append([]string{oidc.ScopeOpenID}, opts.Scopes...)
	}
	for k, def := range map[*string]string{
		&opts.GroupClaim: "groups", &opts.EmailClaim: "email", &opts.NameClaim: "name",
		&opts.EmailVerifiedClaim: "email_verified",
	} {
		if *k == "" {
			*k = def
		}
	}
	return &OIDCAdapter{opts: opts}
}

// Enabled indica si OIDC está activo.
func (a *OIDCAdapter) Enabled() bool { return a.opts.Enabled }

func (a *OIDCAdapter) ctx(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, a.opts.HTTPClient)
}

// init descubre el proveedor una vez; reintenta en la siguiente llamada si
// falla.
func (a *OIDCAdapter) init(ctx context.Context) (*oidc.Provider, *oauth2.Config, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.provider != nil {
		return a.provider, a.oauth, nil
	}
	ctx, cancel := context.WithTimeout(a.ctx(ctx), a.opts.Timeout)
	defer cancel()
	var (
		p   *oidc.Provider
		err error
	)
	if a.opts.DiscoveryURL != "" {
		p, err = a.discover(ctx)
	} else {
		p, err = oidc.NewProvider(ctx, a.opts.IssuerURL)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("security: oidc discovery: %w", err)
	}
	a.provider = p
	a.oauth = &oauth2.Config{
		ClientID:     a.opts.ClientID,
		ClientSecret: a.opts.ClientSecret,
		Endpoint:     p.Endpoint(),
		RedirectURL:  a.opts.RedirectURL,
		Scopes:       a.opts.Scopes,
	}
	return a.provider, a.oauth, nil
}

// discover lee un documento de descubrimiento en una URL distinta de
// <issuer>/.well-known/openid-configuration, conservando el issuer esperado.
func (a *OIDCAdapter) discover(ctx context.Context) (*oidc.Provider, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.opts.DiscoveryURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := a.opts.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("discovery status %d", res.StatusCode)
	}
	var pc oidc.ProviderConfig
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&pc); err != nil {
		return nil, err
	}
	if a.opts.IssuerURL != "" && pc.IssuerURL != a.opts.IssuerURL {
		return nil, fmt.Errorf("issuer mismatch: %q", pc.IssuerURL)
	}
	return pc.NewProvider(ctx), nil
}

// AuthCodeURL construye la URL de autorización con state, nonce y el
// code_challenge S256 del verificador.
func (a *OIDCAdapter) AuthCodeURL(state, nonce, pkceVerifier string) string {
	_, cfg, err := a.init(context.Background())
	if err != nil {
		return ""
	}
	return cfg.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(pkceVerifier))
}

// Exchange canjea el código con el verificador PKCE, verifica la firma del
// ID token, la audiencia, la caducidad y el nonce, y aplica los filtros de
// email_verified y allowed_groups.
func (a *OIDCAdapter) Exchange(ctx context.Context, code, pkceVerifier, nonce string) (out.OIDCClaims, error) {
	p, cfg, err := a.init(ctx)
	if err != nil {
		return out.OIDCClaims{}, err
	}
	ctx, cancel := context.WithTimeout(a.ctx(ctx), a.opts.Timeout)
	defer cancel()
	tok, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(pkceVerifier))
	if err != nil {
		return out.OIDCClaims{}, fmt.Errorf("%w: oidc code exchange", domain.ErrUnauthorized)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok || raw == "" {
		return out.OIDCClaims{}, fmt.Errorf("%w: missing id_token", domain.ErrUnauthorized)
	}
	idt, err := p.Verifier(&oidc.Config{ClientID: a.opts.ClientID}).Verify(ctx, raw)
	if err != nil {
		return out.OIDCClaims{}, fmt.Errorf("%w: invalid id_token", domain.ErrUnauthorized)
	}
	if nonce == "" || idt.Nonce != nonce {
		return out.OIDCClaims{}, fmt.Errorf("%w: nonce mismatch", domain.ErrUnauthorized)
	}
	claims := map[string]any{}
	if err := idt.Claims(&claims); err != nil {
		return out.OIDCClaims{}, fmt.Errorf("%w: claims", domain.ErrUnauthorized)
	}
	// UserInfo completa los claims que el ID token no trae (sin pisarlos).
	if p.UserInfoEndpoint() != "" {
		if ui, err := p.UserInfo(ctx, oauth2.StaticTokenSource(tok)); err == nil && ui.Subject == idt.Subject {
			extra := map[string]any{}
			if ui.Claims(&extra) == nil {
				for k, v := range extra {
					if _, exists := claims[k]; !exists {
						claims[k] = v
					}
				}
			}
		}
	}
	return a.mapClaims(idt.Issuer, idt.Subject, claims)
}

func (a *OIDCAdapter) mapClaims(issuer, subject string, c map[string]any) (out.OIDCClaims, error) {
	res := out.OIDCClaims{
		Issuer:        issuer,
		Subject:       subject,
		Email:         strings.TrimSpace(claimString(c[a.opts.EmailClaim])),
		EmailVerified: claimBool(c[a.opts.EmailVerifiedClaim]),
		Name:          strings.TrimSpace(claimString(c[a.opts.NameClaim])),
		Groups:        claimStrings(c[a.opts.GroupClaim]),
	}
	if res.Subject == "" || res.Email == "" {
		return out.OIDCClaims{}, fmt.Errorf("%w: subject and email claims are required", domain.ErrUnauthorized)
	}
	if a.opts.VerifyEmail && !res.EmailVerified {
		return out.OIDCClaims{}, fmt.Errorf("%w: email not verified", domain.ErrForbidden)
	}
	if len(a.opts.AllowedGroups) > 0 && !slices.ContainsFunc(res.Groups, func(g string) bool {
		return slices.Contains(a.opts.AllowedGroups, g)
	}) {
		return out.OIDCClaims{}, fmt.Errorf("%w: user is not in an allowed group", domain.ErrForbidden)
	}
	return res, nil
}

func claimString(v any) string {
	s, _ := v.(string)
	return s
}

func claimBool(v any) bool {
	switch b := v.(type) {
	case bool:
		return b
	case string:
		return strings.EqualFold(b, "true")
	}
	return false
}

func claimStrings(v any) []string {
	switch g := v.(type) {
	case string:
		if g == "" {
			return nil
		}
		return strings.FieldsFunc(g, func(r rune) bool { return r == ',' || r == ' ' })
	case []any:
		out := make([]string, 0, len(g))
		for _, x := range g {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// ErrOIDCDisabled indica que OIDC no está configurado.
var ErrOIDCDisabled = errors.New("security: oidc disabled")
