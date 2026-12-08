package notify

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// SMTPConfig es la configuración de BRAVOHOME_MAILER_*.
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	Timeout  time.Duration
}

// SMTPMailer implementa out.Mailer con net/smtp. El puerto 465 usa TLS
// implícito; los demás exigen STARTTLS salvo contra loopback (relé local).
type SMTPMailer struct {
	cfg  SMTPConfig
	from *mail.Address
}

var _ out.Mailer = (*SMTPMailer)(nil)

// NewSMTPMailer valida la configuración. Un Host vacío crea un mailer
// desactivado.
func NewSMTPMailer(cfg SMTPConfig) (*SMTPMailer, error) {
	m := &SMTPMailer{cfg: cfg}
	if cfg.Host == "" {
		return m, nil
	}
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("MAILER_FROM: invalid address")
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return nil, fmt.Errorf("MAILER_PORT: invalid port")
	}
	if m.cfg.Timeout <= 0 {
		m.cfg.Timeout = 30 * time.Second
	}
	m.from = from
	return m, nil
}

// Enabled indica si hay SMTP configurado.
func (m *SMTPMailer) Enabled() bool { return m.from != nil }

// errHeaderInjection indica CR/LF en una cabecera (inyección SMTP).
var errHeaderInjection = errors.New("mailer: header contains line breaks")

// BuildMessage compone el mensaje MIME. Rechaza saltos de línea en las
// cabeceras para impedir la inyección de cabeceras.
func BuildMessage(from *mail.Address, m out.Mail, now time.Time) ([]byte, error) {
	to := m.To.String()
	if strings.ContainsAny(to+m.Subject, "\r\n") {
		return nil, errHeaderInjection
	}
	boundary := randomHex(12)
	var b strings.Builder
	header := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	header("From", from.String())
	header("To", to)
	header("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	header("Date", now.Format(time.RFC1123Z))
	header("Message-ID", "<"+randomHex(16)+"@"+domainOf(from.Address)+">")
	header("MIME-Version", "1.0")
	if m.HTML == "" {
		header("Content-Type", `text/plain; charset="utf-8"`)
		header("Content-Transfer-Encoding", "8bit")
		b.WriteString("\r\n" + normalizeNewlines(m.Text))
		return []byte(b.String()), nil
	}
	header("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	b.WriteString("\r\n")
	part := func(ct, body string) {
		b.WriteString("--" + boundary + "\r\nContent-Type: " + ct + "; charset=\"utf-8\"\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
		b.WriteString(normalizeNewlines(body) + "\r\n")
	}
	part("text/plain", m.Text)
	part("text/html", m.HTML)
	b.WriteString("--" + boundary + "--\r\n")
	return []byte(b.String()), nil
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

func domainOf(addr string) string {
	if _, d, ok := strings.Cut(addr, "@"); ok && d != "" {
		return d
	}
	return "bravohome.local"
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Send envía el correo.
func (m *SMTPMailer) Send(ctx context.Context, mm out.Mail) error {
	if !m.Enabled() {
		return errors.New("mailer: not configured")
	}
	msg, err := BuildMessage(m.from, mm, time.Now())
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(m.cfg.Host, strconv.Itoa(m.cfg.Port))
	d := &net.Dialer{Timeout: m.cfg.Timeout}
	tlsCfg := &tls.Config{ServerName: m.cfg.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	if m.cfg.Port == 465 {
		conn, err = (&tls.Dialer{NetDialer: d, Config: tlsCfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("mailer: connect: %w", err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(m.cfg.Timeout))
	}
	c, err := smtp.NewClient(conn, m.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mailer: handshake: %w", err)
	}
	defer func() { _ = c.Close() }()
	if m.cfg.Port != 465 {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(tlsCfg); err != nil {
				return fmt.Errorf("mailer: starttls: %w", err)
			}
		} else if !isLoopback(m.cfg.Host) {
			return errors.New("mailer: server does not offer STARTTLS")
		}
	}
	if m.cfg.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.Host)); err != nil {
			return errors.New("mailer: authentication failed")
		}
	}
	if err := c.Mail(m.from.Address); err != nil {
		return fmt.Errorf("mailer: MAIL FROM: %w", err)
	}
	if err := c.Rcpt(mm.To.String()); err != nil {
		return fmt.Errorf("mailer: RCPT TO: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mailer: DATA: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("mailer: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mailer: send: %w", err)
	}
	return c.Quit()
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
