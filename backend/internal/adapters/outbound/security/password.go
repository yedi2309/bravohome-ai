// Package security implementa los puertos criptográficos y de red de
// BravoHome: Argon2id, tokens opacos, HMAC de API keys, OIDC PKCE, la guardia
// SSRF (publicOnlyDialer + RedirectGuard) y el sanitizador SVG.
package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Argon2Params son los parámetros de Argon2id.
type Argon2Params struct {
	Memory  uint32 // KiB
	Time    uint32
	Threads uint8
	SaltLen uint32
	KeyLen  uint32
}

// DefaultArgon2Params son los parámetros exigidos (NIST SP 800-63B, OWASP
// Password Storage): m=65536 KiB, t=3, p=2, sal de 16 B, clave de 32 B.
var DefaultArgon2Params = Argon2Params{Memory: 64 * 1024, Time: 3, Threads: 2, SaltLen: 16, KeyLen: 32}

// Límites al verificar hashes guardados, para que un hash manipulado no
// provoque un consumo de memoria arbitrario.
const (
	maxArgonMemory  = 1 << 20 // 1 GiB
	maxArgonTime    = 16
	maxArgonThreads = 16
)

// ErrInvalidHash indica un hash con formato no reconocido.
var ErrInvalidHash = errors.New("security: invalid password hash")

// Argon2idHasher implementa out.PasswordHasher con el formato PHC
// "$argon2id$v=19$m=65536,t=3,p=2$<sal>$<clave>".
type Argon2idHasher struct {
	p     Argon2Params
	dummy string
}

var _ out.PasswordHasher = (*Argon2idHasher)(nil)

// NewArgon2idHasher crea el hasher. Precalcula un hash ficticio para
// DummyVerify con los mismos parámetros.
func NewArgon2idHasher(p Argon2Params) (*Argon2idHasher, error) {
	if p.Memory == 0 || p.Time == 0 || p.Threads == 0 || p.SaltLen < 16 || p.KeyLen < 16 {
		return nil, errors.New("security: argon2id parameters too weak")
	}
	h := &Argon2idHasher{p: p}
	dummy, err := h.Hash("bravohome-dummy-password-for-timing")
	if err != nil {
		return nil, err
	}
	h.dummy = dummy
	return h, nil
}

// Hash calcula el hash de una contraseña con sal aleatoria.
func (h *Argon2idHasher) Hash(password string) (string, error) {
	salt := make([]byte, h.p.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("security: salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, h.p.Time, h.p.Memory, h.p.Threads, h.p.KeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, h.p.Memory, h.p.Time, h.p.Threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// Verify compara en tiempo constante.
func (h *Argon2idHasher) Verify(hash, password string) (bool, error) {
	p, salt, key, err := decodeHash(hash)
	if err != nil {
		return false, err
	}
	got := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, uint32(len(key))) //nolint:gosec // len(key) <= 64, validado en decodeHash.
	return subtle.ConstantTimeCompare(got, key) == 1, nil
}

// DummyVerify hace el mismo trabajo que Verify contra un hash ficticio, para
// igualar el tiempo de respuesta cuando la cuenta no existe.
func (h *Argon2idHasher) DummyVerify(password string) {
	_, _ = h.Verify(h.dummy, password)
}

// NeedsRehash indica si un hash usa parámetros distintos de los actuales.
func (h *Argon2idHasher) NeedsRehash(hash string) bool {
	p, _, key, err := decodeHash(hash)
	return err != nil || p.Memory != h.p.Memory || p.Time != h.p.Time || p.Threads != h.p.Threads || len(key) != int(h.p.KeyLen)
}

func decodeHash(hash string) (Argon2Params, []byte, []byte, error) {
	var p Argon2Params
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return p, nil, nil, ErrInvalidHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return p, nil, nil, ErrInvalidHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Threads); err != nil {
		return p, nil, nil, ErrInvalidHash
	}
	if p.Memory == 0 || p.Memory > maxArgonMemory || p.Time == 0 || p.Time > maxArgonTime || p.Threads == 0 || p.Threads > maxArgonThreads {
		return p, nil, nil, ErrInvalidHash
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return p, nil, nil, ErrInvalidHash
	}
	key, err := b64.DecodeString(parts[5])
	if err != nil || len(key) < 16 || len(key) > 64 {
		return p, nil, nil, ErrInvalidHash
	}
	return p, salt, key, nil
}
