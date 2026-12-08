package labelmaker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Marcadores admitidos en BRAVOHOME_LABEL_MAKER_PRINT_COMMAND.
const (
	FileNameToken = "{{.FileName}}" //nolint:gosec // G101: marcador de plantilla, no una credencial.
	CopiesToken   = "{{.Copies}}"   //nolint:gosec // G101: marcador de plantilla, no una credencial.
)

// DefaultPrintTimeout es el plazo de cada ejecución del comando.
const DefaultPrintTimeout = 60 * time.Second

// ErrShellCommand indica un comando de impresión que lanza un intérprete.
var ErrShellCommand = errors.New("labelmaker: print command must not run a shell interpreter")

// shells son los programas que interpretarían texto como comandos. El
// comando se ejecuta siempre sin shell; rechazarlos evita reintroducirla
// con "sh -c" (CWE-78).
var shells = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "dash": true, "ash": true, "ksh": true, "csh": true,
	"tcsh": true, "fish": true, "busybox": true, "env": true, "cmd": true, "powershell": true,
	"pwsh": true, "wsl": true, "xargs": true, "nohup": true, "sudo": true, "doas": true,
}

// CommandPrinter implementa out.LabelPrinter ejecutando el comando
// configurado con exec.Command (argv tokenizado, sin shell) y timeout.
type CommandPrinter struct {
	argv    []string
	timeout time.Duration
	// TempDir es el directorio de los ficheros temporales ("" = el del SO).
	TempDir string
}

var _ out.LabelPrinter = (*CommandPrinter)(nil)

// NewCommandPrinter tokeniza el comando. Un comando vacío crea una
// impresora deshabilitada.
func NewCommandPrinter(command string, timeout time.Duration) (*CommandPrinter, error) {
	if timeout <= 0 {
		timeout = DefaultPrintTimeout
	}
	p := &CommandPrinter{timeout: timeout}
	if strings.TrimSpace(command) == "" {
		return p, nil
	}
	argv, err := SplitCommand(command)
	if err != nil {
		return nil, err
	}
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(argv[0], `\`, "/")))
	base = strings.TrimSuffix(base, ".exe")
	if shells[base] {
		return nil, ErrShellCommand
	}
	p.argv = argv
	return p, nil
}

// Enabled indica si hay comando configurado.
func (p *CommandPrinter) Enabled() bool { return p != nil && len(p.argv) > 0 }

// Print escribe file en un temporal (0600) y ejecuta el comando. Si el
// comando no usa {{.Copies}}, se ejecuta una vez por copia.
func (p *CommandPrinter) Print(ctx context.Context, file []byte, copies int) error {
	if !p.Enabled() {
		return errors.New("labelmaker: printing is not configured")
	}
	if copies < 1 {
		copies = 1
	}
	ext := ".png"
	if bytes.HasPrefix(file, []byte("%PDF-")) {
		ext = ".pdf"
	}
	f, err := os.CreateTemp(p.TempDir, "bravohome-label-*"+ext)
	if err != nil {
		return fmt.Errorf("labelmaker: temp file: %w", err)
	}
	name := f.Name()
	defer func() { _ = os.Remove(name) }()
	if _, err := f.Write(file); err != nil {
		_ = f.Close()
		return fmt.Errorf("labelmaker: temp file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("labelmaker: temp file: %w", err)
	}
	argv, usesCopies := p.args(name, copies)
	runs := copies
	if usesCopies {
		runs = 1
	}
	for range runs {
		if err := p.run(ctx, argv); err != nil {
			return err
		}
	}
	return nil
}

// args sustituye los marcadores; sin {{.FileName}}, el fichero se añade
// como último argumento.
func (p *CommandPrinter) args(file string, copies int) ([]string, bool) {
	argv := make([]string, len(p.argv))
	hasFile, usesCopies := false, false
	for i, a := range p.argv {
		if strings.Contains(a, FileNameToken) {
			hasFile = true
		}
		if strings.Contains(a, CopiesToken) {
			usesCopies = true
		}
		a = strings.ReplaceAll(a, FileNameToken, file)
		argv[i] = strings.ReplaceAll(a, CopiesToken, strconv.Itoa(copies))
	}
	if !hasFile {
		argv = append(argv, file)
	}
	return argv, usesCopies
}

// limitedBuffer guarda como mucho 4 KiB de la salida del comando.
type limitedBuffer struct{ bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := 4096 - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (p *CommandPrinter) run(ctx context.Context, argv []string) error {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // G204: argv del operador, sin shell y con intérpretes rechazados.
	var output limitedBuffer
	cmd.Stdout, cmd.Stderr = &output, &output
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("labelmaker: print command timed out after %s: %w", p.timeout, ctx.Err())
		}
		return fmt.Errorf("labelmaker: print command failed: %w", err)
	}
	return nil
}

// SplitCommand separa un comando en argumentos como lo haría una shell
// POSIX, pero sin expansiones: admite comillas simples y dobles. La barra
// invertida solo escapa un espacio, una comilla u otra barra, de modo que
// las rutas de Windows (C:\Program Files\...) se escriben tal cual. No
// interpreta variables, comodines, tuberías ni redirecciones: "|" o ">"
// llegan como argumentos literales.
func SplitCommand(s string) ([]string, error) {
	var (
		args  []string
		cur   strings.Builder
		inArg bool
		quote rune
	)
	rs := []rune(s)
	escapable := func(i int) bool {
		if i+1 >= len(rs) {
			return false
		}
		switch rs[i+1] {
		case '"', '\'', '\\':
			return true
		case ' ', '\t':
			return quote == 0
		}
		return false
	}
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == 0:
			return nil, errors.New("labelmaker: print command contains a NUL byte")
		case quote == '\'':
			if r == '\'' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\\' && escapable(i):
			i++
			cur.WriteRune(rs[i])
			inArg = true
		case quote == '"':
			if r == '"' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, inArg = r, true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inArg {
				args = append(args, cur.String())
				cur.Reset()
				inArg = false
			}
		default:
			cur.WriteRune(r)
			inArg = true
		}
	}
	if quote != 0 {
		return nil, errors.New("labelmaker: print command has an unterminated quote")
	}
	if inArg {
		args = append(args, cur.String())
	}
	if len(args) == 0 || args[0] == "" {
		return nil, errors.New("labelmaker: print command is empty")
	}
	return args, nil
}
