package notify_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/notify"
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/security"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

type auditSpy struct {
	mu      sync.Mutex
	records []out.AuditRecord
}

func (a *auditSpy) Record(_ context.Context, r out.AuditRecord) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.records = append(a.records, r)
}

func (a *auditSpy) blocked() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, r := range a.records {
		if r.Event == out.AuditSSRFBlocked {
			n++
		}
	}
	return n
}

// webhook levanta un receptor HTTP local y devuelve la URL generic:// de
// Shoutrrr que apunta a él.
func webhook(t *testing.T) (string, <-chan string) {
	t.Helper()
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- string(b)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return "generic://" + u.Host + "/hook?disabletls=yes", got
}

func TestShoutrrrBlocksInternalTargets(t *testing.T) {
	target, got := webhook(t)
	audit := &auditSpy{}
	s := notify.NewShoutrrrSender(security.PublicOnlyPolicy(), audit, 5*time.Second)
	cases := []string{
		target, // loopback
		"generic://169.254.169.254/latest/meta-data?disabletls=yes", // metadatos cloud
		"generic://[64:ff9b::a9fe:a9fe]/latest?disabletls=yes",      // NAT64 de 169.254.169.254
		"generic://10.0.0.1:8080/hook?disabletls=yes",               // red privada
	}
	for _, u := range cases {
		err := s.Send(context.Background(), u, "hello")
		if !errors.Is(err, security.ErrSSRFBlocked) {
			t.Errorf("%s: want ErrSSRFBlocked, got %v", u, err)
		}
		if err != nil && strings.Contains(err.Error(), "hook") {
			t.Errorf("error leaks the URL: %v", err)
		}
	}
	select {
	case <-got:
		t.Fatal("the blocked target must not receive the request")
	default:
	}
	if audit.blocked() == 0 {
		t.Fatal("blocks are audited as ssrf.blocked")
	}
}

func TestShoutrrrDeliversWhenAllowed(t *testing.T) {
	target, got := webhook(t)
	policy := security.PublicOnlyPolicy()
	policy.BlockLocalhost = false // BRAVOHOME_NOTIFIER_BLOCK_LOCALHOST=false
	s := notify.NewShoutrrrSender(policy, nil, 5*time.Second)
	if err := s.Send(context.Background(), target, "Test message from BravoHome"); err != nil {
		t.Fatal(err)
	}
	select {
	case body := <-got:
		if !strings.Contains(body, "Test message from BravoHome") {
			t.Fatalf("body %q", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("message not delivered")
	}
}

func TestShoutrrrRejectsInvalidURLs(t *testing.T) {
	s := notify.NewShoutrrrSender(security.PublicOnlyPolicy(), nil, time.Second)
	for _, u := range []string{"", "not a url", "unknownservice://x"} {
		if err := s.Send(context.Background(), u, "x"); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("%q: want validation error, got %v", u, err)
		}
	}
}

func TestBuildMessage(t *testing.T) {
	from, _ := mail.ParseAddress("BravoHome <noreply@example.com>")
	to := vo.MustEmail("ana@example.com")
	msg, err := notify.BuildMessage(from, out.Mail{To: to, Subject: "Restablecer contraseña", Text: "línea 1\nlínea 2"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s := string(msg)
	if !strings.Contains(s, "To: ana@example.com\r\n") || !strings.Contains(s, "=?utf-8?q?") || !strings.Contains(s, "línea 1\r\nlínea 2") {
		t.Fatalf("message:\n%s", s)
	}
	html, err := notify.BuildMessage(from, out.Mail{To: to, Subject: "s", Text: "t", HTML: "<p>h</p>"}, time.Now())
	if err != nil || !strings.Contains(string(html), "multipart/alternative") {
		t.Fatal("html mails are multipart")
	}
	if _, err := notify.BuildMessage(from, out.Mail{To: to, Subject: "x\r\nBcc: victim@example.com"}, time.Now()); err == nil {
		t.Fatal("header injection must be rejected")
	}
}

func TestSMTPMailerConfig(t *testing.T) {
	m, err := notify.NewSMTPMailer(notify.SMTPConfig{})
	if err != nil || m.Enabled() {
		t.Fatal("no host means disabled")
	}
	if _, err := notify.NewSMTPMailer(notify.SMTPConfig{Host: "smtp.example.com", Port: 587, From: "not an address"}); err == nil {
		t.Fatal("invalid from")
	}
	m, err = notify.NewSMTPMailer(notify.SMTPConfig{Host: "smtp.example.com", Port: 587, From: "noreply@example.com"})
	if err != nil || !m.Enabled() {
		t.Fatal("valid config")
	}
}
