package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Formato del blob cifrado: versión (1 byte) || nonce (12) || cifrado+tag.
const (
	secretBoxVersion = 1
	secretBoxInfo    = "bravohome secretbox v1"
	minSecretLength  = 32
)

// ErrSecretBox es un blob que no se puede descifrar: alterado, de otra
// versión o cifrado con otra clave.
var ErrSecretBox = errors.New("secret box: cannot open")

// SecretBox implementa out.SecretBox con AES-256-GCM (ADR-021). La clave se
// deriva con HKDF-SHA256 del pepper del servidor y una etiqueta propia, así
// que es independiente de la del HMAC de las API keys.
type SecretBox struct {
	aead cipher.AEAD
}

var _ out.SecretBox = (*SecretBox)(nil)

// NewSecretBox deriva la clave de secret (>= 32 bytes, el pepper).
func NewSecretBox(secret []byte) (*SecretBox, error) {
	if len(secret) < minSecretLength {
		return nil, errors.New("secret box: secret must be at least 32 bytes")
	}
	key, err := hkdf.Key(sha256.New, secret, nil, secretBoxInfo, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &SecretBox{aead: aead}, nil
}

// Seal cifra plain con un nonce aleatorio.
func (b *SecretBox) Seal(plain []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	header := append([]byte{secretBoxVersion}, nonce...)
	// La versión va como datos adicionales: cambiarla invalida el tag.
	return b.aead.Seal(header, nonce, plain, header[:1]), nil
}

// Open descifra y autentica un blob de Seal.
func (b *SecretBox) Open(sealed []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < 1+n+b.aead.Overhead() || sealed[0] != secretBoxVersion {
		return nil, ErrSecretBox
	}
	plain, err := b.aead.Open(nil, sealed[1:1+n], sealed[1+n:], sealed[:1])
	if err != nil {
		return nil, ErrSecretBox
	}
	return plain, nil
}
