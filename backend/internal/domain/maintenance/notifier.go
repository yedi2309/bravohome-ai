package maintenance

import (
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// MaxNotifierURLLength limita la URL de Shoutrrr.
const MaxNotifierURLLength = 2083

// TestMessage es el texto enviado por el botón de prueba.
const TestMessage = "Test message from BravoHome"

// Notifier es un canal de notificación Shoutrrr de un usuario en una colección.
//
// La URL suele incluir credenciales del servicio de destino: se trata como
// secreto y nunca se registra en logs ni se devuelve completa al cliente.
type Notifier struct {
	ID       vo.ID
	GroupID  vo.TenantID
	UserID   vo.ID
	Name     string
	URL      string
	IsActive bool
}

// Validate comprueba la forma de la URL. La protección SSRF sobre el destino
// real se aplica en el adaptador de envío, tras resolver DNS.
func (n *Notifier) Validate() error {
	var v domain.Validator
	v.Check(!n.GroupID.IsZero(), "groupId", "is required")
	v.Check(!n.UserID.IsZero(), "userId", "is required")
	v.Check(strings.TrimSpace(n.Name) != "", "name", "is required")
	v.Check(utf8.RuneCountInString(n.Name) <= MaxNameLength, "name", "is too long")
	v.Check(len(n.URL) <= MaxNotifierURLLength, "url", "is too long")
	u, err := url.Parse(n.URL)
	v.Check(err == nil && u.Scheme != "", "url", "must be a Shoutrrr URL (service://...)")
	return v.Err()
}

// RedactedURL devuelve solo el esquema del servicio para mostrarlo sin
// exponer credenciales (p. ej. "discord://***").
func (n *Notifier) RedactedURL() string {
	u, err := url.Parse(n.URL)
	if err != nil || u.Scheme == "" {
		return "***"
	}
	return u.Scheme + "://***"
}
