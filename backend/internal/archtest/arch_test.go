// Package archtest verifica la regla de dependencias de Clean Architecture
// (ADR-002, RNF-01). Falla si alguna capa importa algo que no le corresponde.
package archtest

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// rule describe qué puede importar un conjunto de paquetes.
type rule struct {
	name string
	// dir es el prefijo de ruta relativa a internal/ al que aplica.
	dir string
	// allowInternal son prefijos de paquetes del módulo permitidos.
	allowInternal []string
	// allowThirdParty indica si se admiten módulos de terceros.
	allowThirdParty bool
	// forbiddenStd son paquetes de la librería estándar prohibidos.
	forbiddenStd []string
	// forbiddenInternal son prefijos del módulo prohibidos aunque se permita
	// el resto (para capas exteriores).
	forbiddenInternal []string
	// forbiddenThirdParty son prefijos de terceros prohibidos.
	forbiddenThirdParty []string
}

// ioStd son paquetes estándar de E/S que el núcleo no debe usar.
var ioStd = []string{
	"net", "net/http", "database/sql", "database/sql/driver", "os", "os/exec",
	"io/fs", "unsafe", "syscall", "log", "log/slog", "plugin",
}

func rules() []rule {
	return []rule{
		{
			name:          "domain: solo librería estándar",
			dir:           "domain",
			allowInternal: []string{"internal/domain"},
			forbiddenStd:  ioStd,
		},
		{
			name:          "shared: solo librería estándar",
			dir:           "shared",
			allowInternal: []string{"internal/shared"},
			forbiddenStd:  ioStd,
		},
		{
			name:          "application: solo domain, shared y librería estándar",
			dir:           "application",
			allowInternal: []string{"internal/domain", "internal/application", "internal/shared"},
			forbiddenStd:  ioStd,
		},
		{
			name:              "adapters inbound: sin acceso directo a persistencia",
			dir:               "adapters/inbound",
			allowThirdParty:   true,
			allowInternal:     []string{"internal/"},
			forbiddenInternal: []string{"internal/adapters/outbound"},
			forbiddenStd:      []string{"database/sql", "database/sql/driver", "unsafe"},
			forbiddenThirdParty: []string{
				"entgo.io/", "github.com/jackc/pgx", "modernc.org/sqlite",
				"github.com/meilisearch/",
			},
		},
	}
}

// violation describe un import no permitido.
type violation struct {
	file, imp, reason string
}

func (v violation) String() string { return fmt.Sprintf("%s importa %q: %s", v.file, v.imp, v.reason) }

// isStd indica si path es de la librería estándar (sin punto en el primer
// segmento y fuera del módulo).
func isStd(path, module string) bool {
	if path == module || strings.HasPrefix(path, module+"/") {
		return false
	}
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

// check evalúa un import contra una regla. Devuelve el motivo o "".
func check(r rule, module, imp string) string {
	if isStd(imp, module) {
		if slices.Contains(r.forbiddenStd, imp) {
			return "paquete de E/S prohibido en esta capa"
		}
		return ""
	}
	if rel, ok := strings.CutPrefix(imp, module+"/"); ok {
		for _, f := range r.forbiddenInternal {
			if strings.HasPrefix(rel, f) {
				return "dependencia prohibida hacia " + f
			}
		}
		for _, a := range r.allowInternal {
			if strings.HasPrefix(rel, a) {
				return ""
			}
		}
		return "la regla de dependencias no permite importar " + rel
	}
	for _, f := range r.forbiddenThirdParty {
		if strings.HasPrefix(imp, f) {
			return "librería de persistencia o búsqueda prohibida en esta capa"
		}
	}
	if !r.allowThirdParty {
		return "librería de terceros prohibida en esta capa"
	}
	return ""
}

func modulePath(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatalf("no se puede leer go.mod: %v", err)
	}
	for line := range strings.Lines(string(data)) {
		if m, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(m)
		}
	}
	t.Fatal("go.mod sin directiva module")
	return ""
}

func TestDependencyRule(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	module := modulePath(t, root)
	internal := filepath.Join(root, "internal")
	fset := token.NewFileSet()

	for _, r := range rules() {
		t.Run(r.name, func(t *testing.T) {
			base := filepath.Join(internal, filepath.FromSlash(r.dir))
			if _, err := os.Stat(base); os.IsNotExist(err) {
				t.Skipf("%s todavía no existe", r.dir)
			}
			var found []violation
			files := 0
			err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() || !strings.HasSuffix(path, ".go") {
					return nil
				}
				files++
				f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
				if err != nil {
					return err
				}
				rel, _ := filepath.Rel(root, path)
				for _, is := range f.Imports {
					imp, _ := strconv.Unquote(is.Path.Value)
					if reason := check(r, module, imp); reason != "" {
						found = append(found, violation{filepath.ToSlash(rel), imp, reason})
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range found {
				t.Error(v)
			}
			t.Logf("%d ficheros revisados", files)
		})
	}
}

// TestCheckDetectsViolations comprueba que el verificador detecta
// infracciones conocidas (test del propio test).
func TestCheckDetectsViolations(t *testing.T) {
	const module = "example.com/app"
	byName := map[string]rule{}
	for _, r := range rules() {
		byName[r.dir] = r
	}
	cases := []struct {
		dir, imp string
		wantErr  bool
	}{
		{"domain", "time", false},
		{"domain", "net/mail", false},
		{"domain", "example.com/app/internal/domain/vo", false},
		{"domain", "net/http", true},
		{"domain", "database/sql", true},
		{"domain", "github.com/google/uuid", true},
		{"domain", "entgo.io/ent", true},
		{"domain", "example.com/app/internal/application/dto", true},
		{"domain", "example.com/app/internal/shared", true},
		{"application", "example.com/app/internal/domain/entity", false},
		{"application", "example.com/app/internal/shared", false},
		{"application", "example.com/app/internal/adapters/outbound/search", true},
		{"application", "example.com/app/internal/infrastructure/config", true},
		{"application", "github.com/rs/zerolog", true},
		{"adapters/inbound", "github.com/go-chi/chi/v5", false},
		{"adapters/inbound", "example.com/app/internal/application/ports/in", false},
		{"adapters/inbound", "example.com/app/internal/adapters/outbound/persistence/ent/gen", true},
		{"adapters/inbound", "entgo.io/ent", true},
		{"adapters/inbound", "database/sql", true},
	}
	for _, c := range cases {
		got := check(byName[c.dir], module, c.imp) != ""
		if got != c.wantErr {
			t.Errorf("%s -> %s: violación=%v, se esperaba %v", c.dir, c.imp, got, c.wantErr)
		}
	}
}
