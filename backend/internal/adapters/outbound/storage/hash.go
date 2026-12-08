package storage

import (
	"encoding/hex"
	"io"
	"net/http"
	"os"

	"github.com/zeebo/blake3"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Blake3Hasher implementa out.ContentHasher con BLAKE3-256: el hash
// direcciona el contenido ("<gid>/documents/<hash>") y deduplica subidas.
type Blake3Hasher struct{}

var _ out.ContentHasher = Blake3Hasher{}

// Hash devuelve el BLAKE3 en hexadecimal (64 caracteres) y los bytes leídos.
func (Blake3Hasher) Hash(r io.Reader) (string, int64, error) {
	h := blake3.New()
	n, err := io.Copy(h, r)
	if err != nil {
		return "", n, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// TempSpooler implementa out.Spooler con ficheros temporales del sistema:
// la subida no se mantiene en memoria y se puede releer para hashearla y
// almacenarla.
type TempSpooler struct {
	// Dir es el directorio temporal ("" = os.TempDir()).
	Dir string
}

var _ out.Spooler = TempSpooler{}

// Spool copia hasta limit bytes de r a un fichero temporal. Si r tiene más
// devuelve out.ErrTooLarge y no deja el fichero.
func (s TempSpooler) Spool(r io.Reader, limit int64) (out.SpooledFile, error) {
	f, err := os.CreateTemp(s.Dir, "bh-upload-*")
	if err != nil {
		return nil, err
	}
	n, err := io.Copy(f, io.LimitReader(r, limit+1))
	if err != nil {
		removeQuiet(f)
		return nil, err
	}
	if n > limit {
		removeQuiet(f)
		return nil, out.ErrTooLarge
	}
	head := make([]byte, 512)
	m, _ := f.ReadAt(head, 0)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		removeQuiet(f)
		return nil, err
	}
	return &spooled{File: f, size: n, sniff: http.DetectContentType(head[:m])}, nil
}

type spooled struct {
	*os.File
	size  int64
	sniff string
}

func (s *spooled) Size() int64   { return s.size }
func (s *spooled) Sniff() string { return s.sniff }

// Close cierra y borra el fichero temporal.
func (s *spooled) Close() error {
	removeQuiet(s.File)
	return nil
}
