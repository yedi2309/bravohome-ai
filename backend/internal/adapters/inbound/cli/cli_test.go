package cli_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/cli"
)

type linker struct{ email string }

func (l *linker) IssueResetLink(_ context.Context, email string) (string, error) {
	l.email = email
	return "https://bravohome.example/reset-password?token=t", nil
}

func TestResetPassword(t *testing.T) {
	for _, args := range [][]string{
		{"reset-password", "--email=ana@example.com"},
		{"reset-password", "--email", "ana@example.com"},
		{"reset-password", "ana@example.com"},
	} {
		l := &linker{}
		var out bytes.Buffer
		if err := cli.Run(context.Background(), args, l, &out); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if l.email != "ana@example.com" || out.String() != "https://bravohome.example/reset-password?token=t\n" {
			t.Fatalf("%v: email %q out %q", args, l.email, out.String())
		}
	}
	for _, args := range [][]string{
		{"reset-password"}, {"reset-password", "a@x", "b@x"}, {"reset-password", "--email=a@x", "b@x"}, {"reset-password", "--bogus"},
	} {
		if err := cli.Run(context.Background(), args, &linker{}, &bytes.Buffer{}); !errors.Is(err, cli.ErrUsage) {
			t.Errorf("%v: want usage error, got %v", args, err)
		}
	}
	if err := cli.Run(context.Background(), []string{"drop-database"}, &linker{}, &bytes.Buffer{}); err == nil {
		t.Fatal("unknown command")
	}
}
