package v1

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
)

// DefaultMaxParseMemory es la memoria máxima para formularios multipart
// (BRAVOHOME_WEB_MAX_PARSE_MEMORY); el resto va a disco temporal.
const DefaultMaxParseMemory = 64 << 20

func attachmentResponse(a dto.AttachmentOut) AttachmentResponse {
	return AttachmentResponse{
		ID: a.ID, Type: a.Type, Primary: a.Primary, Title: a.Title, MimeType: a.MimeType, ThumbnailID: a.ThumbnailID,
	}
}

// ExternalAttachmentRequest es el cuerpo de POST .../attachments/external.
type ExternalAttachmentRequest struct {
	Title string `json:"title" validate:"max=255"`
	URL   string `json:"url" validate:"required,max=1024"`
}

// AttachmentUpdateRequest es el cuerpo de PUT .../attachments/{attachment_id}.
type AttachmentUpdateRequest struct {
	Title   string `json:"title" validate:"max=255"`
	Type    string `json:"type" validate:"required"`
	Primary bool   `json:"primary"`
}

func (c *Controller) parseMemory() int64 {
	if c.MaxParseMemory > 0 {
		return c.MaxParseMemory
	}
	return DefaultMaxParseMemory
}

// formFile abre el fichero field de un formulario multipart.
func (c *Controller) formFile(r *http.Request, field string) (multipart.File, *multipart.FileHeader, error) {
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct != "multipart/form-data" {
		return nil, nil, web.NewStatusError(http.StatusUnsupportedMediaType, "content type must be multipart/form-data")
	}
	if err := r.ParseMultipartForm(c.parseMemory()); err != nil { //nolint:gosec // G120: el cuerpo ya está acotado por mid.MaxBodySize (MaxUploadSize o MaxImportSize + 1 MB).
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			return nil, nil, err
		}
		return nil, nil, domain.NewValidation(field, "invalid multipart form")
	}
	f, fh, err := r.FormFile(field)
	if err != nil {
		return nil, nil, domain.NewValidation(field, "is required")
	}
	return f, fh, nil
}

func cleanupForm(r *http.Request) {
	if r.MultipartForm != nil {
		_ = r.MultipartForm.RemoveAll()
	}
}

// HandleAttachmentUpload godoc
//
//	@Summary	Subir un adjunto
//	@Tags		Attachments
//	@Accept		multipart/form-data
//	@Produce	json
//	@Param		id		path		string	true	"ID de la entidad"
//	@Param		file	formData	file	true	"Fichero"
//	@Param		name	formData	string	false	"Título"
//	@Param		type	formData	string	false	"photo|manual|warranty|attachment|receipt"
//	@Param		primary	formData	bool	false	"Foto principal"
//	@Success	201		{object}	AttachmentResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Failure	413		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/{id}/attachments [post]
func (c *Controller) HandleAttachmentUpload(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	extendDeadlines(w, 5*time.Minute)
	defer cleanupForm(r)
	f, fh, err := c.formFile(r, "file")
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	typ := strings.TrimSpace(r.FormValue("type"))
	if typ == "" {
		typ = string(media.TypeAttachment)
	}
	primary := false
	if v := r.FormValue("primary"); v != "" {
		if primary, err = strconv.ParseBool(v); err != nil {
			return domain.NewValidation("primary", "must be true or false")
		}
	}
	title := strings.TrimSpace(r.FormValue("name"))
	if title == "" {
		title = fh.Filename
	}
	out, err := c.Attachments.Upload(r.Context(), a, dto.UploadAttachmentCmd{
		EntityID: id, Title: title, Type: media.AttachmentType(typ), Primary: primary,
		MimeType: fh.Header.Get("Content-Type"), Size: fh.Size,
	}, f)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusCreated, attachmentResponse(out))
	return nil
}

// HandleAttachmentExternal godoc
//
//	@Summary	Añadir un enlace externo como adjunto
//	@Tags		Attachments
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string						true	"ID de la entidad"
//	@Param		payload	body		ExternalAttachmentRequest	true	"Enlace"
//	@Success	201		{object}	AttachmentResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/{id}/attachments/external [post]
func (c *Controller) HandleAttachmentExternal(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req ExternalAttachmentRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	out, err := c.Attachments.AddExternalLink(r.Context(), a, id, req.Title, req.URL)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusCreated, attachmentResponse(out))
	return nil
}

// HandleAttachmentGet godoc
//
//	@Summary		Descargar un adjunto o miniatura
//	@Description	Solo las imágenes raster y los PDF se sirven inline; el resto se descarga como application/octet-stream. Siempre con CSP sandbox. Los enlaces externos responden 302.
//	@Tags			Attachments
//	@Produce		octet-stream
//	@Param			id				path	string	true	"ID de la entidad"
//	@Param			attachment_id	path	string	true	"ID del adjunto"
//	@Success		200
//	@Success		302
//	@Failure		404	{object}	web.ErrorBody
//	@Security		Bearer
//	@Router			/v1/entities/{id}/attachments/{attachment_id} [get]
func (c *Controller) HandleAttachmentGet(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	aid, err := pathID(r, "attachment_id")
	if err != nil {
		return err
	}
	content, rc, err := c.Attachments.Open(r.Context(), a, id, aid)
	if err != nil {
		return err
	}
	if content.ExternalURL != "" {
		http.Redirect(w, r, content.ExternalURL, http.StatusFound)
		return nil
	}
	defer func() { _ = rc.Close() }()
	extendDeadlines(w, 5*time.Minute)
	h := w.Header()
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; style-src 'unsafe-inline'")
	h.Set("Cache-Control", "private, max-age=300")
	disposition, ctype := "attachment", "application/octet-stream"
	if content.Inline {
		disposition, ctype = "inline", content.MimeType
	}
	h.Set("Content-Type", ctype)
	name := content.Title
	if name == "" {
		name = aid.String()
	}
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name}))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
	return nil
}

// HandleAttachmentUpdate godoc
//
//	@Summary	Editar un adjunto
//	@Tags		Attachments
//	@Accept		json
//	@Produce	json
//	@Param		id				path		string					true	"ID de la entidad"
//	@Param		attachment_id	path		string					true	"ID del adjunto"
//	@Param		payload			body		AttachmentUpdateRequest	true	"Cambios"
//	@Success	200				{object}	AttachmentResponse
//	@Failure	400				{object}	web.ErrorBody
//	@Failure	404				{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/{id}/attachments/{attachment_id} [put]
func (c *Controller) HandleAttachmentUpdate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	aid, err := pathID(r, "attachment_id")
	if err != nil {
		return err
	}
	var req AttachmentUpdateRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	out, err := c.Attachments.Update(r.Context(), a, dto.UpdateAttachmentCmd{
		EntityID: id, ID: aid, Title: req.Title, Type: media.AttachmentType(req.Type), Primary: req.Primary,
	})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, attachmentResponse(out))
	return nil
}

// HandleAttachmentDelete godoc
//
//	@Summary	Borrar un adjunto
//	@Tags		Attachments
//	@Param		id				path	string	true	"ID de la entidad"
//	@Param		attachment_id	path	string	true	"ID del adjunto"
//	@Success	204
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/{id}/attachments/{attachment_id} [delete]
func (c *Controller) HandleAttachmentDelete(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	aid, err := pathID(r, "attachment_id")
	if err != nil {
		return err
	}
	if err := c.Attachments.Delete(r.Context(), a, id, aid); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}
