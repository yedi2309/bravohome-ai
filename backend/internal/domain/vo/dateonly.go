package vo

import (
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// DateLayout es el formato externo de una fecha sin hora.
const DateLayout = time.DateOnly // "2006-01-02"

// DateOnly es una fecha de calendario sin hora ni zona. Se almacena como
// medianoche UTC para evitar desplazamientos de un día por zona horaria
// (purchase_date, sold_date, warranty_expires, date, scheduled_date).
type DateOnly struct {
	t time.Time
}

// NewDateOnly construye la fecha y, m, d.
func NewDateOnly(y int, m time.Month, d int) DateOnly {
	return DateOnly{t: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}

// DateOf toma el día de calendario de t en su propia zona horaria.
func DateOf(t time.Time) DateOnly {
	if t.IsZero() {
		return DateOnly{}
	}
	y, m, d := t.Date()
	return NewDateOnly(y, m, d)
}

// ParseDateOnly acepta "YYYY-MM-DD". La cadena vacía produce la fecha cero.
// También acepta un timestamp RFC 3339 y toma solo su parte de fecha, para
// compatibilidad con clientes que envían "2024-05-01T00:00:00Z".
func ParseDateOnly(s string) (DateOnly, error) {
	if s == "" {
		return DateOnly{}, nil
	}
	if t, err := time.Parse(DateLayout, s); err == nil {
		return DateOf(t), nil
	}
	if len(s) >= 10 {
		if t, err := time.Parse(DateLayout, s[:10]); err == nil {
			if _, err2 := time.Parse(time.RFC3339, s); err2 == nil {
				return DateOf(t), nil
			}
		}
	}
	return DateOnly{}, domain.NewValidation("date", "must be YYYY-MM-DD")
}

// IsZero indica si la fecha no está definida.
func (d DateOnly) IsZero() bool { return d.t.IsZero() }

// Time devuelve la medianoche UTC del día.
func (d DateOnly) Time() time.Time { return d.t }

// Equal compara dos fechas.
func (d DateOnly) Equal(o DateOnly) bool { return d.t.Equal(o.t) }

// Before indica si d es anterior a o.
func (d DateOnly) Before(o DateOnly) bool { return d.t.Before(o.t) }

// After indica si d es posterior a o.
func (d DateOnly) After(o DateOnly) bool { return d.t.After(o.t) }

// AddDays suma n días.
func (d DateOnly) AddDays(n int) DateOnly { return DateOnly{t: d.t.AddDate(0, 0, n)} }

// String devuelve "YYYY-MM-DD" o "" si es cero.
func (d DateOnly) String() string {
	if d.IsZero() {
		return ""
	}
	return d.t.Format(DateLayout)
}

// MarshalText implementa encoding.TextMarshaler.
func (d DateOnly) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (d *DateOnly) UnmarshalText(b []byte) error {
	v, err := ParseDateOnly(string(b))
	if err != nil {
		return err
	}
	*d = v
	return nil
}
