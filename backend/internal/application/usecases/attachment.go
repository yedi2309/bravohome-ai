package usecases

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// MaxExternalURLLength limita los enlaces externos (columna path).
const MaxExternalURLLength = 1024

// AttachmentUseCase implementa in.AttachmentUseCase (UC8) y el worker de
// miniaturas.
type AttachmentUseCase struct {
	d    *CollectionDeps
	m    *MediaDeps
	opts MediaOptions
}

var _ in.AttachmentUseCase = (*AttachmentUseCase)(nil)

// NewAttachmentUseCase crea el caso de uso.
func NewAttachmentUseCase(d *CollectionDeps, m *MediaDeps, opts MediaOptions) (*AttachmentUseCase, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	if err := m.check(); err != nil {
		return nil, err
	}
	if d.Attachments == nil {
		return nil, errIncomplete
	}
	opts.defaults()
	return &AttachmentUseCase{d: d, m: m, opts: opts}, nil
}

func attachmentOut(a media.Attachment) dto.AttachmentOut {
	return dto.AttachmentOut{ID: a.ID, Type: a.Type, Primary: a.Primary, Title: a.Title, MimeType: a.MimeType, ThumbnailID: a.ThumbnailID}
}

// Upload guarda el fichero en "<gid>/documents/<blake3>" (deduplicado por
// contenido), crea el adjunto y encola su miniatura si es una imagen.
func (uc *AttachmentUseCase) Upload(ctx context.Context, actor dto.Actor, cmd dto.UploadAttachmentCmd, r io.Reader) (dto.AttachmentOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.AttachmentOut{}, err
	}
	e, err := uc.d.Entities.FindByID(ctx, actor.Tenant, cmd.EntityID)
	if err != nil {
		return dto.AttachmentOut{}, err
	}
	f, err := uc.m.Spooler.Spool(r, uc.opts.MaxUploadBytes)
	if err != nil {
		return dto.AttachmentOut{}, err
	}
	defer func() { _ = f.Close() }()
	cmd.Size = f.Size()
	if err := cmd.Validate(); err != nil {
		return dto.AttachmentOut{}, err
	}
	hash, _, err := uc.m.Hasher.Hash(f)
	if err != nil {
		return dto.AttachmentOut{}, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return dto.AttachmentOut{}, err
	}
	a := media.Attachment{
		ID: vo.NewID(), EntityID: &e.ID, Type: cmd.Type, Primary: cmd.Primary, Title: strings.TrimSpace(cmd.Title),
		Path: transfer.DocumentKey(actor.Tenant, hash), MimeType: media.ResolveMime(f.Sniff(), cmd.MimeType),
	}
	if err := a.Validate(); err != nil {
		return dto.AttachmentOut{}, err
	}
	exists, err := uc.m.Blobs.Exists(ctx, a.Path)
	if err != nil {
		return dto.AttachmentOut{}, err
	}
	if !exists {
		if err := uc.m.Blobs.Put(ctx, a.Path, f, a.MimeType); err != nil {
			return dto.AttachmentOut{}, err
		}
	}
	created, err := uc.create(ctx, actor.Tenant, a)
	if err != nil {
		if !exists {
			gcBlobs(ctx, uc.m.Blobs, uc.d.Attachments, []string{a.Path})
		}
		return dto.AttachmentOut{}, err
	}
	uc.enqueueThumbnail(ctx, actor.Tenant, created)
	uc.d.publish(actor.Tenant, out.TopicEntityMutation)
	return attachmentOut(created), nil
}

// create persiste el adjunto y mantiene una única foto principal: la
// marcada, o la primera foto si la entidad no tenía ninguna.
func (uc *AttachmentUseCase) create(ctx context.Context, tenant vo.TenantID, a media.Attachment) (media.Attachment, error) {
	var created media.Attachment
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		if created, err = uc.d.Attachments.Create(ctx, tenant, a); err != nil {
			return err
		}
		return uc.ensurePrimary(ctx, tenant, *a.EntityID, &created)
	})
	return created, err
}

func (uc *AttachmentUseCase) ensurePrimary(ctx context.Context, tenant vo.TenantID, entityID vo.ID, a *media.Attachment) error {
	if a.Type != media.TypePhoto {
		return nil
	}
	if a.Primary {
		return uc.d.Attachments.SetPrimary(ctx, tenant, entityID, a.ID)
	}
	all, err := uc.d.Attachments.ListByEntity(ctx, tenant, entityID)
	if err != nil {
		return err
	}
	if p := media.PickPrimary(all); p != nil && *p == a.ID {
		a.Primary = true
		return uc.d.Attachments.SetPrimary(ctx, tenant, entityID, a.ID)
	}
	return nil
}

// enqueueThumbnail encola la miniatura; un fallo de la cola no invalida la
// subida (la acción create-missing-thumbnails la regenera).
func (uc *AttachmentUseCase) enqueueThumbnail(ctx context.Context, tenant vo.TenantID, a media.Attachment) bool {
	if !uc.opts.Thumbnails || uc.m.Queue == nil || uc.m.Images == nil || !a.NeedsThumbnail() || a.EntityID == nil {
		return false
	}
	payload, _ := json.Marshal(dto.ThumbnailJob{Tenant: tenant.ID(), EntityID: *a.EntityID, AttachmentID: a.ID})
	return uc.m.Queue.Enqueue(ctx, out.QueueThumbnails, payload) == nil
}

// AddExternalLink guarda un enlace http(s) como adjunto (mime link/url).
func (uc *AttachmentUseCase) AddExternalLink(ctx context.Context, actor dto.Actor, entityID vo.ID, title, rawURL string) (dto.AttachmentOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.AttachmentOut{}, err
	}
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		len(rawURL) > MaxExternalURLLength || !utf8.ValidString(rawURL) {
		return dto.AttachmentOut{}, domain.NewValidation("url", "must be an http or https URL without credentials")
	}
	e, err := uc.d.Entities.FindByID(ctx, actor.Tenant, entityID)
	if err != nil {
		return dto.AttachmentOut{}, err
	}
	a := media.Attachment{
		ID: vo.NewID(), EntityID: &e.ID, Type: media.TypeAttachment, Title: strings.TrimSpace(title),
		Path: rawURL, MimeType: media.ExternalLinkMime,
	}
	if a.Title == "" {
		a.Title = u.Host
	}
	if err := a.Validate(); err != nil {
		return dto.AttachmentOut{}, err
	}
	created, err := uc.d.Attachments.Create(ctx, actor.Tenant, a)
	if err != nil {
		return dto.AttachmentOut{}, err
	}
	uc.d.publish(actor.Tenant, out.TopicEntityMutation)
	return attachmentOut(created), nil
}

// Open devuelve los metadatos y el contenido de un adjunto o miniatura. Lo
// usan también los tokens de rol attachments (assetMW): solo exige un actor
// válido en la colección. Solo las imágenes raster y PDF se sirven inline.
func (uc *AttachmentUseCase) Open(ctx context.Context, actor dto.Actor, entityID, id vo.ID) (dto.AttachmentContent, io.ReadCloser, error) {
	if err := actor.Validate(); err != nil {
		return dto.AttachmentContent{}, nil, err
	}
	a, err := uc.d.Attachments.FindByID(ctx, actor.Tenant, entityID, id)
	if err != nil {
		return dto.AttachmentContent{}, nil, err
	}
	c := dto.AttachmentContent{MimeType: a.MimeType, Title: a.Title, Inline: media.IsInlineSafe(a.MimeType)}
	if isExternal(a) {
		c.ExternalURL, c.Inline = a.Path, false
		return c, nil, nil
	}
	if !strings.HasPrefix(a.Path, actor.Tenant.String()+"/") {
		return dto.AttachmentContent{}, nil, domain.ErrNotFound // defensa en profundidad
	}
	rc, err := uc.m.Blobs.Get(ctx, a.Path)
	if err != nil {
		return dto.AttachmentContent{}, nil, err
	}
	return c, rc, nil
}

// Update cambia título, tipo y foto principal.
func (uc *AttachmentUseCase) Update(ctx context.Context, actor dto.Actor, cmd dto.UpdateAttachmentCmd) (dto.AttachmentOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.AttachmentOut{}, err
	}
	var updated media.Attachment
	err := uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		a, err := uc.d.Attachments.FindByID(ctx, actor.Tenant, cmd.EntityID, cmd.ID)
		if err != nil {
			return err
		}
		if a.Type == media.TypeThumbnail || cmd.Type == media.TypeThumbnail {
			return domain.NewValidation("type", "thumbnails cannot be edited")
		}
		a.Title, a.Type, a.Primary = strings.TrimSpace(cmd.Title), cmd.Type, cmd.Primary
		if err := a.Validate(); err != nil {
			return err
		}
		if updated, err = uc.d.Attachments.Update(ctx, actor.Tenant, a); err != nil {
			return err
		}
		if updated.Primary {
			return uc.d.Attachments.SetPrimary(ctx, actor.Tenant, cmd.EntityID, updated.ID)
		}
		return nil
	})
	if err != nil {
		return dto.AttachmentOut{}, err
	}
	uc.d.publish(actor.Tenant, out.TopicEntityMutation)
	return attachmentOut(updated), nil
}

// Delete borra el adjunto, su miniatura y los blobs que queden huérfanos.
func (uc *AttachmentUseCase) Delete(ctx context.Context, actor dto.Actor, entityID, id vo.ID) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	a, err := uc.d.Attachments.FindByID(ctx, actor.Tenant, entityID, id)
	if err != nil {
		return err
	}
	if a.Type == media.TypeThumbnail {
		return domain.ErrNotFound // las miniaturas se borran con su original
	}
	paths := []string{}
	if !isExternal(a) {
		paths = append(paths, a.Path)
	}
	if a.ThumbnailID != nil {
		if th, err := uc.d.Attachments.FindByID(ctx, actor.Tenant, entityID, *a.ThumbnailID); err == nil {
			paths = append(paths, th.Path)
		}
	}
	if err := uc.d.Attachments.Delete(ctx, actor.Tenant, entityID, id); err != nil {
		return err
	}
	gcBlobs(ctx, uc.m.Blobs, uc.d.Attachments, paths)
	uc.d.publish(actor.Tenant, out.TopicEntityMutation)
	return nil
}

// GenerateThumbnail es el worker de la cola thumbnails: decodifica el
// original, genera la miniatura y la enlaza. Si el adjunto ya no existe o ya
// tiene miniatura no hace nada (mensajes repetidos son inocuos).
func (uc *AttachmentUseCase) GenerateThumbnail(ctx context.Context, job dto.ThumbnailJob) error {
	if uc.m.Images == nil {
		return ErrFeatureUnavailable
	}
	tenant, err := vo.NewTenantID(job.Tenant)
	if err != nil {
		return err
	}
	a, err := uc.d.Attachments.FindByID(ctx, tenant, job.EntityID, job.AttachmentID)
	if isNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !a.NeedsThumbnail() {
		return nil
	}
	rc, err := uc.m.Blobs.Get(ctx, a.Path)
	if err != nil {
		return err
	}
	data, mime, err := uc.m.Images.Thumbnail(rc, a.MimeType, uc.opts.ThumbnailWidth, uc.opts.ThumbnailHeight)
	_ = rc.Close()
	if err != nil {
		return err
	}
	hash, _, err := uc.m.Hasher.Hash(bytes.NewReader(data))
	if err != nil {
		return err
	}
	key := transfer.DocumentKey(tenant, hash)
	if ok, err := uc.m.Blobs.Exists(ctx, key); err != nil {
		return err
	} else if !ok {
		if err := uc.m.Blobs.Put(ctx, key, bytes.NewReader(data), mime); err != nil {
			return err
		}
	}
	thumb := media.Attachment{ID: vo.NewID(), Type: media.TypeThumbnail, Title: "thumbnail", Path: key, MimeType: mime}
	if err := thumb.Validate(); err != nil {
		return err
	}
	if err := uc.d.Attachments.LinkThumbnail(ctx, tenant, a.ID, thumb); err != nil {
		gcBlobs(ctx, uc.m.Blobs, uc.d.Attachments, []string{key})
		return err
	}
	uc.d.publish(tenant, out.TopicEntityMutation)
	return nil
}
