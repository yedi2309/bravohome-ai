package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
)

// secretBytes es la entropía de cada token: 256 bits.
const secretBytes = 32

// OpaqueTokenService implementa out.TokenService (ADR-005).
//   - Tokens de sesión, reset e invitación: 32 bytes aleatorios en base64url;
//     se guarda su SHA-256 (el secreto tiene entropía completa, no necesita
//     una función lenta).
//   - API keys: "bh_" + 32 bytes; se guarda HMAC-SHA256 con un pepper de
//     servidor (>= 32 bytes), de modo que una copia de la base de datos sin
//     el pepper no permite validar claves (MITRE T1552).
type OpaqueTokenService struct {
	pepper []byte
}

var _ out.TokenService = (*OpaqueTokenService)(nil)

// NewOpaqueTokenService crea el servicio; falla si el pepper es corto.
func NewOpaqueTokenService(pepper []byte) (*OpaqueTokenService, error) {
	if len(pepper) < identity.MinAPIKeyPepperBytes {
		return nil, fmt.Errorf("security: api key pepper must be at least %d bytes", identity.MinAPIKeyPepperBytes)
	}
	return &OpaqueTokenService{pepper: append([]byte(nil), pepper...)}, nil
}

// RandomSecret devuelve 32 bytes aleatorios en base64url sin relleno (43
// caracteres, válidos también como verificador PKCE).
func (s *OpaqueTokenService) RandomSecret() (string, error) {
	b := make([]byte, secretBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("security: random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// NewSessionToken devuelve un token opaco y su SHA-256.
func (s *OpaqueTokenService) NewSessionToken() (string, []byte, error) {
	plain, err := s.RandomSecret()
	if err != nil {
		return "", nil, err
	}
	return plain, s.HashSessionToken(plain), nil
}

// HashSessionToken calcula el SHA-256 de un token.
func (s *OpaqueTokenService) HashSessionToken(plain string) []byte {
	sum := sha256.Sum256([]byte(plain))
	return sum[:]
}

// NewAPIKey devuelve "bh_<secreto>" y su HMAC-SHA256.
func (s *OpaqueTokenService) NewAPIKey() (string, []byte, error) {
	secret, err := s.RandomSecret()
	if err != nil {
		return "", nil, err
	}
	plain := identity.APIKeyPrefix + secret
	return plain, s.HashAPIKey(plain), nil
}

// HashAPIKey calcula el HMAC-SHA256 de una API key con el pepper.
func (s *OpaqueTokenService) HashAPIKey(plain string) []byte {
	m := hmac.New(sha256.New, s.pepper)
	m.Write([]byte(plain))
	return m.Sum(nil)
}

// PKCEChallenge calcula el code_challenge S256 de un verificador (RFC 7636).
func PKCEChallenge(verifier string) (string, error) {
	if len(verifier) < 43 || len(verifier) > 128 {
		return "", errors.New("security: pkce verifier must be 43..128 characters")
	}
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:]), nil
}
