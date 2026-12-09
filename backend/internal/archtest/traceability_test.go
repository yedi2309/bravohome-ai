package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestMustRequirementsAreTraceable hace cumplir docs/traceability.md: cada
// requisito "Must" de docs/user-stories.md tiene al menos un test, y cada
// referencia `ruta::Test` apunta a un test que existe.
func TestMustRequirementsAreTraceable(t *testing.T) {
	// Arrange
	root := filepath.Join("..", "..", "..")
	stories := read(t, filepath.Join(root, "docs", "user-stories.md"))
	matrix := read(t, filepath.Join(root, "docs", "traceability.md"))

	mustRe := regexp.MustCompile(`(?m)^\| \*\*(RN?F-\d+)\*\* \|.*\*\*Must\*\*`)
	rowRe := regexp.MustCompile(`(?m)^\| (RN?F-\d+) \|.*$`)
	refRe := regexp.MustCompile("`([^`]+?)::([^`]+)`")

	rows := map[string]string{}
	for _, m := range rowRe.FindAllStringSubmatch(matrix, -1) {
		rows[m[1]] = m[0]
	}

	// Act + Assert: todo "Must" tiene fila con al menos una referencia.
	musts := mustRe.FindAllStringSubmatch(stories, -1)
	if len(musts) < 20 {
		t.Fatalf("only %d Must requirements parsed from user-stories.md; did the table format change?", len(musts))
	}
	for _, m := range musts {
		row, ok := rows[m[1]]
		if !ok {
			t.Errorf("%s is Must but has no row in docs/traceability.md", m[1])
			continue
		}
		if len(refRe.FindAllString(row, -1)) == 0 {
			t.Errorf("%s has no test reference", m[1])
		}
	}

	// Cada referencia existe.
	checked := 0
	for id, row := range rows {
		for _, ref := range refRe.FindAllStringSubmatch(row, -1) {
			file, name := ref[1], ref[2]
			body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
			if err != nil {
				t.Errorf("%s: %s does not exist", id, file)
				continue
			}
			checked++
			src := string(body)
			var found bool
			switch {
			case strings.HasSuffix(file, ".go"):
				found = strings.Contains(src, "func "+name+"(")
			case strings.HasSuffix(file, ".yml"):
				found = regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(name) + `:\s*$`).MatchString(src)
			default: // Vitest, Playwright y node:test: el título literal del test.
				found = strings.Contains(src, "'"+name+"'") || strings.Contains(src, `"`+name+`"`)
			}
			if !found {
				t.Errorf("%s: %s does not contain %q", id, file, name)
			}
		}
	}
	t.Logf("%d Must requirements, %d test references verified", len(musts), checked)
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
