// Package vo define los value objects del dominio: tipos inmutables que se
// validan al construirse y se comparan por valor.
package vo

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// ID es un identificador UUID (RFC 9562) implementado solo con la librería
// estándar para mantener el dominio libre de dependencias externas.
type ID [16]byte

// NilID es el ID cero.
var NilID ID

// NewID genera un UUID versión 4 aleatorio.
func NewID() ID {
	var id ID
	if _, err := rand.Read(id[:]); err != nil {
		// crypto/rand.Read no falla en plataformas soportadas (Go >= 1.24).
		panic(fmt.Sprintf("vo: crypto/rand failed: %v", err))
	}
	id[6] = (id[6] & 0x0f) | 0x40 // versión 4
	id[8] = (id[8] & 0x3f) | 0x80 // variante RFC 9562
	return id
}

// ParseID acepta la forma canónica 8-4-4-4-12 en hexadecimal.
func ParseID(s string) (ID, error) {
	var id ID
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return NilID, domain.NewValidation("id", "must be a UUID")
	}
	buf := make([]byte, 0, 32)
	buf = append(buf, s[0:8]...)
	buf = append(buf, s[9:13]...)
	buf = append(buf, s[14:18]...)
	buf = append(buf, s[19:23]...)
	buf = append(buf, s[24:36]...)
	if _, err := hex.Decode(id[:], buf); err != nil {
		return NilID, domain.NewValidation("id", "must be a UUID")
	}
	return id, nil
}

// MustParseID es ParseID que entra en pánico; solo para tests y constantes.
func MustParseID(s string) ID {
	id, err := ParseID(s)
	if err != nil {
		panic(err)
	}
	return id
}

// IsZero indica si es el ID nulo.
func (id ID) IsZero() bool { return id == NilID }

// String devuelve la forma canónica en minúsculas.
func (id ID) String() string {
	var b [36]byte
	hex.Encode(b[0:8], id[0:4])
	b[8] = '-'
	hex.Encode(b[9:13], id[4:6])
	b[13] = '-'
	hex.Encode(b[14:18], id[6:8])
	b[18] = '-'
	hex.Encode(b[19:23], id[8:10])
	b[23] = '-'
	hex.Encode(b[24:36], id[10:16])
	return string(b[:])
}

// MarshalText implementa encoding.TextMarshaler.
func (id ID) MarshalText() ([]byte, error) { return []byte(id.String()), nil }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (id *ID) UnmarshalText(b []byte) error {
	parsed, err := ParseID(string(b))
	if err != nil {
		return err
	}
	*id = parsed
	return nil
}

// IDPtr devuelve un puntero a una copia de id, o nil si id es cero.
func IDPtr(id ID) *ID {
	if id.IsZero() {
		return nil
	}
	return &id
}
