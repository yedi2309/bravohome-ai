package archtest

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSourcesHaveNoNULBytes detecta ficheros corruptos. En carpetas
// sincronizadas (p. ej. Synology Drive) se observó que regenerar código Ent
// podía dejar ficheros rellenos con bytes NUL; este test impide que lleguen
// a un commit sin que nadie lo note.
func TestSourcesHaveNoNULBytes(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	exts := map[string]bool{".go": true, ".sql": true, ".mod": true, ".sum": true, ".yml": true, ".yaml": true}
	checked := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "testdata" || strings.HasPrefix(name, ".") && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !exts[filepath.Ext(path)] {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		checked++
		if i := bytes.IndexByte(data, 0); i >= 0 {
			rel, _ := filepath.Rel(root, path)
			t.Errorf("%s contiene un byte NUL en la posición %d: regenera o restaura el fichero", rel, i)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d ficheros revisados", checked)
}
