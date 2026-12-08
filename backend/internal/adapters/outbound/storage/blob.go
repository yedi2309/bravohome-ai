// Package storage implementa los puertos de almacenamiento: el
// GoCloudBlobAdapter (gocloud.dev/blob), el hash de contenido BLAKE3 y el
// spooler de ficheros temporales para subidas.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"gocloud.dev/blob"
	_ "gocloud.dev/blob/azureblob" // registra azblob:// (Fase 9, ADR-018)
	"gocloud.dev/blob/fileblob"
	_ "gocloud.dev/blob/gcsblob" // registra gs://
	_ "gocloud.dev/blob/memblob" // registra mem://
	_ "gocloud.dev/blob/s3blob"  // registra s3:// (AWS, MinIO, R2...)
	"gocloud.dev/gcerrors"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// GoCloudBlobAdapter implementa out.BlobStore sobre un bucket de gocloud.dev.
// Las claves las construye la aplicación ("<gid>/documents/<hash>"); aun así
// el adaptador rechaza cualquier clave que intente salir del bucket.
type GoCloudBlobAdapter struct {
	bucket *blob.Bucket
}

var _ out.BlobStore = (*GoCloudBlobAdapter)(nil)

// Open abre el bucket de BRAVOHOME_STORAGE_CONN_STRING con el prefijo
// BRAVOHOME_STORAGE_PREFIX_PATH.
//
// Con file:// el prefijo es un directorio relativo a la ruta del bucket
// ("file:///./" + ".data" = ./.data), que se crea si no existe. Con otros
// esquemas (mem://, s3://, gs://, azblob://) es un prefijo de clave. Las
// credenciales de los drivers cloud vienen de su cadena estándar (variables
// AWS_*, GOOGLE_APPLICATION_CREDENTIALS, AZURE_*), nunca de la URL (ADR-018).
func Open(ctx context.Context, connString, prefix string) (*GoCloudBlobAdapter, error) {
	u, err := url.Parse(connString)
	if err != nil {
		return nil, fmt.Errorf("storage: invalid connection string: %w", err)
	}
	prefix = strings.Trim(prefix, "/")
	if u.Scheme == "file" {
		dir := filepath.Join(filepath.FromSlash(fileURLPath(u)), filepath.FromSlash(prefix))
		b, err := fileblob.OpenBucket(dir, &fileblob.Options{CreateDir: true, DirFileMode: 0o750, NoTempDir: true})
		if err != nil {
			return nil, fmt.Errorf("storage: open %s: %w", dir, err)
		}
		return &GoCloudBlobAdapter{bucket: b}, nil
	}
	b, err := blob.OpenBucket(ctx, connString)
	if err != nil {
		return nil, fmt.Errorf("storage: open bucket: %w", err)
	}
	if prefix != "" {
		b = blob.PrefixedBucket(b, prefix+"/")
	}
	return &GoCloudBlobAdapter{bucket: b}, nil
}

// fileURLPath convierte file:///./x, file:///C:/x y file:///var/x en rutas.
func fileURLPath(u *url.URL) string {
	p := u.Path
	if u.Host != "" && u.Host != "localhost" {
		p = u.Host + p // file://./data
	}
	switch {
	case strings.HasPrefix(p, "/./"), p == "/.":
		return "." + strings.TrimPrefix(p, "/.")
	case len(p) > 2 && p[0] == '/' && p[2] == ':': // /C:/...
		return p[1:]
	case p == "":
		return "."
	}
	return p
}

// NewMemory crea un almacenamiento en memoria (tests).
func NewMemory(ctx context.Context) *GoCloudBlobAdapter {
	b, err := blob.OpenBucket(ctx, "mem://")
	if err != nil {
		panic(err)
	}
	return &GoCloudBlobAdapter{bucket: b}
}

// errBadKey indica una clave fuera del bucket.
var errBadKey = domain.NewValidation("key", "is not a valid storage key")

// checkKey rechaza claves vacías, absolutas, con "..", barras invertidas o
// bytes de control (defensa en profundidad frente a path traversal).
func checkKey(key string) error {
	if key == "" || strings.HasPrefix(key, "/") || strings.ContainsAny(key, "\\\x00") {
		return errBadKey
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return errBadKey
		}
		for _, r := range seg {
			if r < 0x20 || r == 0x7f {
				return errBadKey
			}
		}
	}
	return nil
}

func mapErr(err error) error {
	if gcerrors.Code(err) == gcerrors.NotFound {
		return domain.ErrNotFound
	}
	return err
}

// Put escribe r en key. Si la escritura falla, el objeto no queda creado.
func (a *GoCloudBlobAdapter) Put(ctx context.Context, key string, r io.Reader, contentType string) error {
	if err := checkKey(key); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	w, err := a.bucket.NewWriter(ctx, key, &blob.WriterOptions{ContentType: contentType})
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		cancel() // aborta la escritura
		_ = w.Close()
		return err
	}
	return w.Close()
}

// Get abre key para lectura.
func (a *GoCloudBlobAdapter) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := checkKey(key); err != nil {
		return nil, err
	}
	r, err := a.bucket.NewReader(ctx, key, nil)
	if err != nil {
		return nil, mapErr(err)
	}
	return r, nil
}

// Exists indica si key existe.
func (a *GoCloudBlobAdapter) Exists(ctx context.Context, key string) (bool, error) {
	if err := checkKey(key); err != nil {
		return false, err
	}
	return a.bucket.Exists(ctx, key)
}

// Delete borra key; no es un error si no existe.
func (a *GoCloudBlobAdapter) Delete(ctx context.Context, key string) error {
	if err := checkKey(key); err != nil {
		return err
	}
	if err := a.bucket.Delete(ctx, key); err != nil && gcerrors.Code(err) != gcerrors.NotFound {
		return err
	}
	return nil
}

// DeletePrefix borra todas las claves bajo prefix ("<gid>/").
func (a *GoCloudBlobAdapter) DeletePrefix(ctx context.Context, prefix string) error {
	if err := checkKey(strings.TrimSuffix(prefix, "/")); err != nil {
		return err
	}
	it := a.bucket.List(&blob.ListOptions{Prefix: strings.TrimSuffix(prefix, "/") + "/"})
	for {
		obj, err := it.Next(ctx)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := a.bucket.Delete(ctx, obj.Key); err != nil && gcerrors.Code(err) != gcerrors.NotFound {
			return err
		}
	}
}

// Close cierra el bucket.
func (a *GoCloudBlobAdapter) Close() error { return a.bucket.Close() }

// removeQuiet borra un fichero temporal ignorando errores.
func removeQuiet(f *os.File) {
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
}
