package labeling

import (
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// Capacidad máxima de contenido por formato (OWASP API4: acota el trabajo
// del codificador). QR: modo byte, corrección M; Data Matrix: 144x144 ASCII.
const (
	MaxQRBytes         = 2048
	MaxDataMatrixBytes = 1556
	MaxLinearChars     = 80
)

// code39Chars son los caracteres del Code 39 estándar.
const code39Chars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ-. $/+%"

// CheckBarcodeContent valida que data se puede codificar en el formato f.
// Las longitudes de EAN/UPC admiten el dígito de control (que se verifica) o
// no (se calcula al codificar).
func CheckBarcodeContent(f BarcodeFormat, data string) error {
	if !f.Valid() {
		return domain.NewValidation("format", "unsupported barcode format")
	}
	if data == "" {
		return domain.NewValidation("data", "is required")
	}
	switch f {
	case "qr":
		if len(data) > MaxQRBytes {
			return domain.NewValidation("data", "is too long for a QR code")
		}
	case "datamatrix":
		if len(data) > MaxDataMatrixBytes {
			return domain.NewValidation("data", "is too long for a Data Matrix code")
		}
	case "code128":
		if utf8.RuneCountInString(data) > MaxLinearChars {
			return domain.NewValidation("data", "is too long for a linear barcode")
		}
		for i := 0; i < len(data); i++ {
			if data[i] > 127 {
				return domain.NewValidation("data", "code128 only encodes ASCII")
			}
		}
	case "code39":
		if len(data) > MaxLinearChars {
			return domain.NewValidation("data", "is too long for a linear barcode")
		}
		for _, r := range strings.ToUpper(data) {
			if !strings.ContainsRune(code39Chars, r) {
				return domain.NewValidation("data", "contains characters code39 cannot encode")
			}
		}
	case "ean13":
		return checkGTIN(data, 12)
	case "ean8":
		return checkGTIN(data, 7)
	case "upca":
		return checkGTIN(data, 11)
	}
	return nil
}

// checkGTIN acepta n dígitos (sin control) o n+1 con control correcto.
func checkGTIN(data string, n int) error {
	if !allDigits(data) || (len(data) != n && len(data) != n+1) {
		return domain.NewValidation("data", "has the wrong number of digits")
	}
	if len(data) == n+1 && !ValidGTINChecksum(data) {
		return domain.NewValidation("data", "has an invalid check digit")
	}
	return nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ValidGTINChecksum comprueba el dígito de control GS1 (módulo 10) de un
// GTIN-8, UPC-A (12), EAN-13 o GTIN-14.
func ValidGTINChecksum(code string) bool {
	if len(code) < 2 || !allDigits(code) {
		return false
	}
	sum := 0
	// Desde el dígito anterior al de control, pesos 3, 1, 3...
	for i, w := len(code)-2, 3; i >= 0; i, w = i-1, 4-w {
		sum += int(code[i]-'0') * w
	}
	return (10-sum%10)%10 == int(code[len(code)-1]-'0')
}

// ParseProductCode valida un código de producto para la búsqueda por código
// de barras: GTIN-8, UPC-A, EAN-13 o GTIN-14 con dígito de control correcto.
// Devuelve el código sin espacios.
func ParseProductCode(raw string) (string, error) {
	code := strings.TrimSpace(raw)
	switch len(code) {
	case 8, 12, 13, 14:
	default:
		return "", domain.NewValidation("productEAN", "must have 8, 12, 13 or 14 digits")
	}
	if !allDigits(code) {
		return "", domain.NewValidation("productEAN", "must contain only digits")
	}
	if !ValidGTINChecksum(code) {
		return "", domain.NewValidation("productEAN", "has an invalid check digit")
	}
	return code, nil
}
