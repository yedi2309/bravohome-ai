package reporting

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
)

// Estructura del ZIP:
//
//	manifest.json
//	data/<tabla>.json              una por cada tabla de transfer.Tables
//	blobs/documents/<blake3>       adjuntos y miniaturas
//	blobs/icons/<sha256>.<ext>     iconos personalizados
const (
	manifestName = "manifest.json"
	dataDir      = "data/"
	blobsDir     = "blobs/"
)

// BackupLimits son las defensas frente a Zip Bomb (OWASP A05/API4).
type BackupLimits struct {
	// MaxArchiveBytes es el tamaño máximo del ZIP (MaxImportSize).
	MaxArchiveBytes int64
	// MaxUncompressedBytes es la suma máxima de tamaños descomprimidos.
	MaxUncompressedBytes int64
	// MaxTableBytes es el tamaño máximo descomprimido de un JSON de tabla.
	MaxTableBytes int64
	// MaxEntries es el número máximo de entradas del ZIP.
	MaxEntries int
	// MaxRatio es la proporción máxima descomprimido/comprimido de una
	// entrada (las de menos de 1 MiB descomprimido no se comprueban).
	MaxRatio int64
}

// DefaultBackupLimits son los límites por defecto: ZIP de 1 GiB, 4 GiB
// descomprimidos, tablas de 512 MiB, 250.000 entradas y ratio 200:1.
func DefaultBackupLimits(maxArchive int64) BackupLimits {
	return BackupLimits{
		MaxArchiveBytes: maxArchive, MaxUncompressedBytes: 4 << 30, MaxTableBytes: 512 << 20,
		MaxEntries: 250_000, MaxRatio: 200,
	}
}

// ZipArchive implementa out.BackupArchive.
type ZipArchive struct {
	Limits BackupLimits
	// TempDir es el directorio de los ficheros temporales ("" = os.TempDir()).
	TempDir string
}

var _ out.BackupArchive = (*ZipArchive)(nil)

// --- Escritura ----------------------------------------------------------------------

// Write genera el ZIP en w. Los blobs se copian en streaming desde open.
func (z *ZipArchive) Write(ctx context.Context, w io.Writer, m transfer.Manifest, s transfer.Snapshot, open out.BlobOpener, progress func(done, total int)) error {
	zw := zip.NewWriter(w)
	if err := writeJSON(zw, manifestName, wireManifest(m)); err != nil {
		return err
	}
	tables := toWire(&s)
	ptrs := tables.tablePtrs()
	for _, t := range transfer.Tables {
		if err := writeJSON(zw, dataDir+t+".json", ptrs[t]); err != nil {
			return err
		}
	}
	for i, key := range m.Blobs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := copyBlob(ctx, zw, key, open); err != nil {
			return err
		}
		if progress != nil {
			progress(i+1, len(m.Blobs))
		}
	}
	return zw.Close()
}

func writeJSON(zw *zip.Writer, name string, v any) error {
	f, err := zw.Create(name)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	return enc.Encode(v)
}

func copyBlob(ctx context.Context, zw *zip.Writer, key string, open out.BlobOpener) error {
	r, err := open(ctx, key)
	if err != nil {
		return fmt.Errorf("backup: open blob %s: %w", key, err)
	}
	defer func() { _ = r.Close() }()
	// Los documentos ya suelen estar comprimidos (JPEG, PDF): Store evita
	// gastar CPU sin ganar espacio.
	f, err := zw.CreateHeader(&zip.FileHeader{Name: blobsDir + key, Method: zip.Store})
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return err
}

// --- Lectura ------------------------------------------------------------------------

// entryRe son los únicos nombres de entrada aceptados. Al ser una lista
// blanca anclada, no pueden contener "..", rutas absolutas, barras invertidas
// ni unidades de Windows (Zip Slip).
var entryRe = regexp.MustCompile(`^(?:manifest\.json|data/[a-z_]+\.json|blobs/documents/[a-f0-9]{64}|blobs/icons/[a-f0-9]{64}\.(?:svg|png|jpg|webp|gif))$`)

// dirRe son las entradas de directorio toleradas (se ignoran).
var dirRe = regexp.MustCompile(`^(?:data|blobs|blobs/documents|blobs/icons)/$`)

func invalid(reason string) error {
	return domain.NewValidation("file", "invalid backup: "+reason)
}

// CheckEntryName valida el nombre de una entrada del ZIP.
func CheckEntryName(name string) error {
	if name != path.Clean(name) && !dirRe.MatchString(name) {
		return invalid("entry path is not canonical")
	}
	if !entryRe.MatchString(name) && !dirRe.MatchString(name) {
		return invalid("unexpected entry " + quoteName(name))
	}
	return nil
}

func quoteName(n string) string {
	if len(n) > 80 {
		n = n[:80] + "..."
	}
	return fmt.Sprintf("%q", n)
}

// Open copia el ZIP a un fichero temporal (con límite de tamaño) y lo valida.
func (z *ZipArchive) Open(ctx context.Context, r io.Reader) (out.Backup, error) {
	f, err := os.CreateTemp(z.TempDir, "bh-import-*.zip")
	if err != nil {
		return nil, err
	}
	cleanup := func() { _ = f.Close(); _ = os.Remove(f.Name()) }
	n, err := io.Copy(f, io.LimitReader(r, z.Limits.MaxArchiveBytes+1))
	if err != nil {
		cleanup()
		return nil, err
	}
	if n > z.Limits.MaxArchiveBytes {
		cleanup()
		return nil, out.ErrTooLarge
	}
	b, err := z.OpenReaderAt(ctx, f, n)
	if err != nil {
		cleanup()
		return nil, err
	}
	b.cleanup = cleanup
	return b, nil
}

// OpenReaderAt valida un ZIP ya disponible para acceso aleatorio.
func (z *ZipArchive) OpenReaderAt(ctx context.Context, ra io.ReaderAt, size int64) (*zipBackup, error) {
	zr, err := zip.NewReader(ra, size)
	if err != nil {
		return nil, invalid("not a zip file")
	}
	if len(zr.File) > z.Limits.MaxEntries {
		return nil, invalid("too many entries")
	}
	b := &zipBackup{files: map[string]*zip.File{}, limits: z.Limits}
	var total uint64
	for _, f := range zr.File {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := CheckEntryName(f.Name); err != nil {
			return nil, err
		}
		if f.Mode()&os.ModeSymlink != 0 || (f.Mode().Type() != 0 && !f.Mode().IsDir()) {
			return nil, invalid("links and special files are not allowed")
		}
		if dirRe.MatchString(f.Name) {
			continue
		}
		if f.Method != zip.Store && f.Method != zip.Deflate {
			return nil, invalid("unsupported compression method")
		}
		if _, dup := b.files[f.Name]; dup {
			return nil, invalid("duplicated entry " + quoteName(f.Name))
		}
		total += f.UncompressedSize64
		if total > toU64(z.Limits.MaxUncompressedBytes) {
			return nil, invalid("uncompressed size exceeds the limit")
		}
		if f.UncompressedSize64 > 1<<20 && (f.CompressedSize64 == 0 || f.UncompressedSize64/f.CompressedSize64 > toU64(z.Limits.MaxRatio)) {
			return nil, invalid("compression ratio exceeds the limit")
		}
		b.files[f.Name] = f
	}
	if err := b.load(); err != nil {
		return nil, err
	}
	return b, nil
}

// zipBackup es un backup abierto.
type zipBackup struct {
	files    map[string]*zip.File
	limits   BackupLimits
	manifest transfer.Manifest
	snapshot transfer.Snapshot
	blobs    map[string]bool
	cleanup  func()
}

// readEntry lee una entrada sin superar limit ni su tamaño declarado.
func (b *zipBackup) readEntry(name string, limit int64) ([]byte, error) {
	f := b.files[name]
	if f == nil {
		return nil, invalid("missing " + name)
	}
	if f.UncompressedSize64 > toU64(limit) {
		return nil, invalid(name + " is too large")
	}
	rc, err := f.Open()
	if err != nil {
		return nil, invalid("cannot read " + name)
	}
	defer func() { _ = rc.Close() }()
	size := toI64(f.UncompressedSize64)
	data, err := io.ReadAll(io.LimitReader(rc, size+1))
	if err != nil {
		return nil, invalid("corrupted entry " + name)
	}
	if int64(len(data)) != size {
		return nil, invalid("entry size does not match its header")
	}
	return data, nil
}

func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data")
	}
	return nil
}

// load lee manifest y tablas y comprueba la coherencia con los blobs.
func (b *zipBackup) load() error {
	raw, err := b.readEntry(manifestName, 64<<20)
	if err != nil {
		return err
	}
	var wm wireManifest
	if err := decodeStrict(raw, &wm); err != nil {
		return invalid("malformed manifest.json")
	}
	b.manifest = transfer.Manifest(wm)
	var tables wireTables
	ptrs := tables.tablePtrs()
	for _, t := range transfer.Tables {
		data, err := b.readEntry(dataDir+t+".json", b.limits.MaxTableBytes)
		if err != nil {
			return err
		}
		if err := decodeStrict(data, ptrs[t]); err != nil {
			return invalid("malformed " + t + ".json")
		}
	}
	for name := range b.files {
		if strings.HasPrefix(name, dataDir) && !slices.Contains(transfer.Tables, strings.TrimSuffix(strings.TrimPrefix(name, dataDir), ".json")) {
			return invalid("unexpected entry " + quoteName(name))
		}
	}
	b.snapshot = fromWire(&tables)
	if err := b.manifest.Check(&b.snapshot); err != nil {
		return err
	}
	// Todo blob del manifest debe estar en el ZIP y todo blob del ZIP en el
	// manifest; y deben ser exactamente los que referencian los datos.
	b.blobs = map[string]bool{}
	for _, k := range b.manifest.Blobs {
		if b.files[blobsDir+k] == nil {
			return invalid("missing blob " + quoteName(k))
		}
		b.blobs[k] = true
	}
	for name := range b.files {
		if k, ok := strings.CutPrefix(name, blobsDir); ok && !b.blobs[k] {
			return invalid("blob not listed in the manifest " + quoteName(k))
		}
	}
	if !slices.Equal(b.snapshot.BlobKeys(), slices.Sorted(func(yield func(string) bool) {
		for k := range b.blobs {
			if !yield(k) {
				return
			}
		}
	})) {
		return invalid("blobs do not match the referenced files")
	}
	return nil
}

func (b *zipBackup) Manifest() transfer.Manifest { return b.manifest }
func (b *zipBackup) Snapshot() transfer.Snapshot { return b.snapshot }

// OpenBlob abre un blob del manifest, limitado a su tamaño declarado.
func (b *zipBackup) OpenBlob(key string) (io.ReadCloser, error) {
	if !b.blobs[key] {
		return nil, domain.ErrNotFound
	}
	f := b.files[blobsDir+key]
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(rc, toI64(f.UncompressedSize64)), rc}, nil
}

// toU64 convierte un límite positivo; los negativos cuentan como 0.
func toU64(n int64) uint64 {
	if n < 0 {
		return 0
	}
	return uint64(n)
}

// toI64 satura los tamaños declarados que no caben en int64.
func toI64(n uint64) int64 {
	if n > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(n)
}

// Close borra el fichero temporal.
func (b *zipBackup) Close() error {
	if b.cleanup != nil {
		b.cleanup()
		b.cleanup = nil
	}
	return nil
}
