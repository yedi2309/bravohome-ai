// Package audit implementa out.SecurityAuditLogger: eventos de seguridad
// estructurados en JSON (NIST CSF Detect, SP 800-53 AU-2/AU-9).
//
// Defensas aplicadas a cada registro:
//   - se descartan las claves de Detail con nombre sensible (password, token,
//     secret, key, cookie, authorization, email...), aunque el llamante las
//     envíe por error;
//   - los valores se truncan y se eliminan caracteres de control, para evitar
//     inyección de líneas en el log (CWE-117);
//   - los identificadores son UUID opacos, nunca nombres ni emails.
package audit

import (
	"context"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/rs/zerolog"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// maxValueLen acota cada valor de Detail.
const maxValueLen = 256

// sensitiveKeys son fragmentos de clave que nunca se registran.
var sensitiveKeys = []string{
	"password", "passwd", "secret", "token", "apikey", "api_key", "key", "cookie",
	"authorization", "session", "email", "mail", "pepper", "credential", "otp", "code",
}

// Logger escribe eventos de auditoría con zerolog.
type Logger struct {
	log zerolog.Logger
}

var _ out.SecurityAuditLogger = (*Logger)(nil)

// New crea un logger de auditoría que escribe JSON en w.
func New(w io.Writer) *Logger {
	return &Logger{log: zerolog.New(w).With().Str("log", "audit").Logger()}
}

// FromLogger reutiliza un logger existente añadiendo el campo log=audit.
func FromLogger(l zerolog.Logger) *Logger {
	return &Logger{log: l.With().Str("log", "audit").Logger()}
}

// Record registra el evento. Nunca falla ni bloquea al llamante.
func (l *Logger) Record(_ context.Context, r out.AuditRecord) {
	at := r.At
	if at.IsZero() {
		at = time.Now().UTC()
	}
	level := zerolog.InfoLevel
	switch r.Outcome {
	case out.OutcomeFailure, out.OutcomeDenied:
		level = zerolog.WarnLevel
	}
	if r.Event == out.AuditInventoryWiped || r.Event == out.AuditGroupDeleted || r.Event == out.AuditSSRFBlocked {
		level = zerolog.WarnLevel
	}
	ev := l.log.WithLevel(level).
		Time("at", at.UTC()).
		Str("event", string(r.Event)).
		Str("outcome", string(r.Outcome))
	if r.Actor != nil {
		ev = ev.Str("actor", r.Actor.String())
	}
	if r.Tenant != nil {
		ev = ev.Str("tenant", r.Tenant.String())
	}
	if d := SanitizeDetail(r.Detail); len(d) > 0 {
		ev = ev.Interface("detail", d)
	}
	ev.Send()
}

// SanitizeDetail aplica las reglas de redacción a Detail.
func SanitizeDetail(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		if isSensitive(k) {
			continue
		}
		out[clean(k, 64)] = clean(v, maxValueLen)
	}
	return out
}

func isSensitive(k string) bool {
	k = strings.ToLower(k)
	for _, s := range sensitiveKeys {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

func clean(s string, max int) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= max {
			b.WriteString("…")
			break
		}
		if unicode.IsControl(r) {
			r = ' '
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// Nop descarta los eventos (tests).
type Nop struct{}

// Record no hace nada.
func (Nop) Record(context.Context, out.AuditRecord) {}
