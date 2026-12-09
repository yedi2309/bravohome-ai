package notify_test

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/notify"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// fakeSMTP es un relé SMTP mínimo en loopback, sin STARTTLS. Devuelve por
// el canal la transcripción de comandos y el cuerpo DATA recibido.
func fakeSMTP(t *testing.T) (port int, got <-chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	ch := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		r := bufio.NewReader(conn)
		write := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		var log strings.Builder
		write("220 fake ESMTP")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				ch <- log.String()
				return
			}
			line = strings.TrimRight(line, "\r\n")
			log.WriteString(line + "\n")
			switch strings.ToUpper(strings.SplitN(line, " ", 2)[0]) {
			case "EHLO", "HELO":
				write("250-fake\r\n250 8BITMIME")
			case "DATA":
				write("354 go ahead")
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					log.WriteString(l)
				}
				write("250 queued")
			case "QUIT":
				write("221 bye")
				ch <- log.String()
				return
			default:
				write("250 ok")
			}
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, ch
}

func TestSMTPMailerSendsOverLoopbackRelay(t *testing.T) {
	port, got := fakeSMTP(t)
	m, err := notify.NewSMTPMailer(notify.SMTPConfig{Host: "127.0.0.1", Port: port, From: "BravoHome <noreply@example.com>", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	err = m.Send(context.Background(), out.Mail{
		To: vo.MustEmail("ana@example.com"), Subject: "Restablecer contraseña",
		Text: "Enlace: https://bravohome.example/reset-password?token=abc",
	})
	if err != nil {
		t.Fatal(err)
	}
	transcript := <-got
	for _, want := range []string{
		"MAIL FROM:<noreply@example.com>",
		"RCPT TO:<ana@example.com>",
		"To: ana@example.com",
		"reset-password?token=abc",
	} {
		if !strings.Contains(transcript, want) {
			t.Errorf("missing %q in transcript:\n%s", want, transcript)
		}
	}
}
