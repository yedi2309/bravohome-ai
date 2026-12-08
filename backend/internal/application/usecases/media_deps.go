package usecases

import (
	"context"
	"errors"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// MediaDeps agrupa los puertos de adjuntos, CSV, backups y trabajos
// asíncronos (Fase 5). Images y Queue pueden ser nil: sin ellos no se
// generan miniaturas ni se pueden lanzar trabajos.
type MediaDeps struct {
	Blobs     out.BlobStore
	Hasher    out.ContentHasher
	Spooler   out.Spooler
	Images    out.ImageProcessor
	Queue     out.JobQueue
	CSV       out.InventoryCSV
	Archive   out.BackupArchive
	Snapshots out.SnapshotRepository
	Exports   out.ExportRepository
	Groups    out.GroupRepository
}

// MediaOptions reflejan BRAVOHOME_WEB_MAX_UPLOAD_SIZE, BRAVOHOME_THUMBNAIL_*
// y el modo demo.
type MediaOptions struct {
	MaxUploadBytes  int64
	Thumbnails      bool
	ThumbnailWidth  int
	ThumbnailHeight int
	Demo            bool
	AppVersion      string
}

func (o *MediaOptions) defaults() {
	if o.MaxUploadBytes <= 0 {
		o.MaxUploadBytes = 10 << 20
	}
	if o.ThumbnailWidth <= 0 {
		o.ThumbnailWidth = 500
	}
	if o.ThumbnailHeight <= 0 {
		o.ThumbnailHeight = 500
	}
}

func (d *MediaDeps) check() error {
	if d == nil || d.Blobs == nil || d.Hasher == nil || d.Spooler == nil || d.CSV == nil ||
		d.Archive == nil || d.Snapshots == nil || d.Exports == nil || d.Groups == nil {
		return errors.New("usecases: incomplete media dependencies")
	}
	return nil
}

// gcBlobs borra los blobs de paths que ya no referencia ningún adjunto. Es
// best-effort: un fallo deja un blob huérfano, nunca borra uno en uso.
func gcBlobs(ctx context.Context, blobs out.BlobStore, atts out.AttachmentRepository, paths []string) {
	if blobs == nil || atts == nil {
		return
	}
	for _, p := range paths {
		if p == "" {
			continue
		}
		if n, err := atts.CountByPath(ctx, p); err == nil && n == 0 {
			_ = blobs.Delete(ctx, p)
		}
	}
}

// pathsDiff devuelve las rutas de before que no están en after.
func pathsDiff(before, after []string) []string {
	keep := make(map[string]struct{}, len(after))
	for _, p := range after {
		keep[p] = struct{}{}
	}
	var gone []string
	for _, p := range before {
		if _, ok := keep[p]; !ok {
			gone = append(gone, p)
		}
	}
	return gone
}

// collectGarbage ejecuta fn (que borra datos de la colección) y después
// borra los blobs que hayan quedado sin referencia.
func collectGarbage(ctx context.Context, blobs out.BlobStore, atts out.AttachmentRepository, tenant vo.TenantID, fn func() error) error {
	if blobs == nil || atts == nil {
		return fn()
	}
	before, err := atts.Paths(ctx, tenant)
	if err != nil {
		return err
	}
	if err := fn(); err != nil {
		return err
	}
	after, err := atts.Paths(ctx, tenant)
	if err != nil {
		return nil // el borrado ya se hizo; los blobs quedan para otra pasada
	}
	gcBlobs(ctx, blobs, atts, pathsDiff(before, after))
	return nil
}

// isExternal indica si el adjunto no tiene blob.
func isExternal(a media.Attachment) bool { return a.IsExternalLink() }

// errIncomplete indica que faltan dependencias obligatorias.
var errIncomplete = errors.New("usecases: incomplete dependencies")
