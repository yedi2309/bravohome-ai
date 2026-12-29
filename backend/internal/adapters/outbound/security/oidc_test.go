package security

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// fakeIdP es un proveedor OIDC mínimo: descubrimiento, JWKS, autorización
// (devuelve un código) y token (comprueba PKCE S256 y firma un ID token).
type fakeIdP struct {
	srv    *httptest.Server
	key    *rsa.PrivateKey
	claims map[string]any

	mu        sync.Mutex
	challenge string
	nonce     string
}

func newFakeIdP(t *testing.T) *fakeIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		t.Fatal(err)
	}
	idp := &fakeIdP{key: key, claims: map[string]any{}}
	mux := http.NewServeMux()
	idp.srv = httptest.NewServer(mux)
	t.Cleanup(idp.srv.Close)
	iss := idp.srv.URL
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": iss, "authorization_endpoint": iss + "/auth", "token_endpoint": iss + "/token",
			"jwks_uri": iss + "/jwks", "id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		idp.mu.Lock()
		challenge, nonce := idp.challenge, idp.nonce
		idp.mu.Unlock()
		got, err := PKCEChallenge(r.PostForm.Get("code_verifier"))
		if r.PostForm.Get("code") != "good-code" || err != nil || got != challenge {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		claims := map[string]any{
			"iss": iss, "sub": "user-123", "aud": "bravohome", "nonce": nonce,
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
		}
		for k, v := range idp.claims {
			claims[k] = v
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "at", "token_type": "Bearer", "expires_in": 3600, "id_token": idp.sign(t, claims),
		})
	})
	return idp
}

func (i *fakeIdP) sign(t *testing.T, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: i.key}, (&jose.SignerOptions{}).WithHeader("kid", "k1"))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(claims)
	obj, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := obj.CompactSerialize()
	return s
}

// authorize simula la visita del navegador al IdP: guarda el challenge y el
// nonce de la URL de autorización.
func (i *fakeIdP) authorize(t *testing.T, authURL string) {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("state") == "" || q.Get("nonce") == "" {
		t.Fatalf("authorization URL lacks PKCE/state/nonce: %s", authURL)
	}
	i.mu.Lock()
	i.challenge, i.nonce = q.Get("code_challenge"), q.Get("nonce")
	i.mu.Unlock()
}

const verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"

func newTestOIDC(idp *fakeIdP, mutate func(*OIDCOptions)) *OIDCAdapter {
	opts := OIDCOptions{
		Enabled: true, IssuerURL: idp.srv.URL, ClientID: "bravohome", ClientSecret: "s",
		RedirectURL: "http://localhost/api/v1/users/login/oidc/callback", Timeout: 5 * time.Second,
	}
	if mutate != nil {
		mutate(&opts)
	}
	return NewOIDCAdapter(opts)
}

func TestOIDCPKCEFlow(t *testing.T) {
	idp := newFakeIdP(t)
	idp.claims = map[string]any{"email": "ana@example.com", "email_verified": true, "name": "Ana", "groups": []string{"family"}}
	a := newTestOIDC(idp, func(o *OIDCOptions) { o.AllowedGroups = []string{"family"}; o.VerifyEmail = true })

	idp.authorize(t, a.AuthCodeURL("state-1", "nonce-1", verifier))
	claims, err := a.Exchange(t.Context(), "good-code", verifier, "nonce-1")

	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "user-123" || claims.Issuer != idp.srv.URL || claims.Email != "ana@example.com" || !claims.EmailVerified || claims.Name != "Ana" {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestOIDCRejectsWrongVerifierNonceAndFilters(t *testing.T) {
	idp := newFakeIdP(t)
	idp.claims = map[string]any{"email": "ana@example.com", "email_verified": "false", "groups": "staff guests"}
	cases := map[string]struct {
		mutate   func(*OIDCOptions)
		verifier string
		nonce    string
		want     error
	}{
		"wrong pkce verifier": {nil, strings.Repeat("x", 43), "nonce-1", domain.ErrUnauthorized},
		"nonce mismatch":      {nil, verifier, "other-nonce", domain.ErrUnauthorized},
		"email not verified":  {func(o *OIDCOptions) { o.VerifyEmail = true }, verifier, "nonce-1", domain.ErrForbidden},
		"group not allowed":   {func(o *OIDCOptions) { o.AllowedGroups = []string{"family"} }, verifier, "nonce-1", domain.ErrForbidden},
		"audience mismatch":   {func(o *OIDCOptions) { o.ClientID = "other-client" }, verifier, "nonce-1", domain.ErrUnauthorized},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			a := newTestOIDC(idp, tc.mutate)
			idp.authorize(t, a.AuthCodeURL("s", "nonce-1", verifier))

			_, err := a.Exchange(t.Context(), "good-code", tc.verifier, tc.nonce)

			if !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
		})
	}
}

func TestOIDCGroupsAsSpaceSeparatedString(t *testing.T) {
	idp := newFakeIdP(t)
	idp.claims = map[string]any{"email": "ana@example.com", "groups": "staff family"}
	a := newTestOIDC(idp, func(o *OIDCOptions) { o.AllowedGroups = []string{"family"} })
	idp.authorize(t, a.AuthCodeURL("s", "n", verifier))

	if _, err := a.Exchange(t.Context(), "good-code", verifier, "n"); err != nil {
		t.Fatal(err)
	}
}
