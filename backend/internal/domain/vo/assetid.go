package vo

import (
	"strconv"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// AssetID es el identificador numérico legible de una entidad dentro de su
// colección. Se serializa con al menos 6 dígitos y un guion antes de los tres
// últimos: 1 -> "000-001", 1234567 -> "1234-567". El valor 0 significa "sin
// asignar".
type AssetID int64

// ParseAssetID acepta "000-001", "1" o "#1" (forma de búsqueda).
func ParseAssetID(s string) (AssetID, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if s == "" {
		return 0, domain.NewValidation("assetId", "is empty")
	}
	if strings.Count(s, "-") > 1 || strings.HasPrefix(s, "-") || strings.HasSuffix(s, "-") {
		return 0, domain.NewValidation("assetId", "invalid format")
	}
	digits := strings.ReplaceAll(s, "-", "")
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, domain.NewValidation("assetId", "must contain only digits")
		}
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, domain.NewValidation("assetId", "out of range")
	}
	return AssetID(n), nil
}

// IsZero indica si el Asset ID no está asignado.
func (a AssetID) IsZero() bool { return a == 0 }

// Int64 devuelve el valor numérico.
func (a AssetID) Int64() int64 { return int64(a) }

// Next devuelve el siguiente Asset ID.
func (a AssetID) Next() AssetID { return a + 1 }

// String devuelve la forma guionada ("000-001").
func (a AssetID) String() string {
	if a < 0 {
		return "-" + (-a).String()
	}
	s := strconv.FormatInt(int64(a), 10)
	if len(s) < 6 {
		s = strings.Repeat("0", 6-len(s)) + s
	}
	return s[:len(s)-3] + "-" + s[len(s)-3:]
}

// MarshalText implementa encoding.TextMarshaler.
func (a AssetID) MarshalText() ([]byte, error) { return []byte(a.String()), nil }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (a *AssetID) UnmarshalText(b []byte) error {
	v, err := ParseAssetID(string(b))
	if err != nil {
		return err
	}
	*a = v
	return nil
}
