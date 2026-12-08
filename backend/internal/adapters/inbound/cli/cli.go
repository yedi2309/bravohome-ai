// Package cli implementa los subcomandos offline del binario:
//
//	bravohome reset-password --email=<addr>
//	bravohome reset-password <addr>
//
// El comando ejecuta las migraciones (al abrir la base de datos), genera un
// token de restablecimiento de 1 h y muestra la URL por la salida estándar.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
)

// ResetLinker emite enlaces de restablecimiento (in.AuthUseCase).
type ResetLinker interface {
	IssueResetLink(ctx context.Context, email string) (string, error)
}

// ErrUsage indica argumentos incorrectos.
var ErrUsage = errors.New("usage: bravohome reset-password --email=<addr>")

// Run ejecuta el subcomando de args.
func Run(ctx context.Context, args []string, auth ResetLinker, stdout io.Writer) error {
	if len(args) == 0 {
		return ErrUsage
	}
	switch args[0] {
	case "reset-password":
		fs := flag.NewFlagSet("reset-password", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		email := fs.String("email", "", "email of the account")
		if err := fs.Parse(args[1:]); err != nil {
			return ErrUsage
		}
		if *email == "" && fs.NArg() == 1 {
			*email = fs.Arg(0)
		}
		if *email == "" || fs.NArg() > 1 || (fs.NArg() == 1 && fs.Arg(0) != *email) {
			return ErrUsage
		}
		link, err := auth.IssueResetLink(ctx, *email)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, link)
		return err
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}
