package v1

import (
	"bytes"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// ImportResultResponse resume una importación CSV.
type ImportResultResponse struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
}

// ExportResponse describe un trabajo de exportación o importación.
type ExportResponse struct {
	ID        vo.ID     `json:"id"`
	Kind      string    `json:"kind"`
	Status    string    `json:"status"`
	Progress  int       `json:"progress"`
	SizeBytes int64     `json:"sizeBytes"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func exportResponse(e dto.ExportOut) ExportResponse {
	return ExportResponse{
		ID: e.ID, Kind: string(e.Kind), Status: string(e.Status), Progress: e.Progress, SizeBytes: e.SizeBytes,
		Error: e.Error, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
}

// LongTransferTimeout es el plazo de lectura y escritura de las rutas que
// mueven ficheros grandes (backups); el resto conserva
// BRAVOHOME_WEB_READ_TIMEOUT y BRAVOHOME_WEB_WRITE_TIMEOUT.
const LongTransferTimeout = 30 * time.Minute

// extendDeadlines amplía los plazos de la conexión solo para esta petición.
func extendDeadlines(w http.ResponseWriter, d time.Duration) {
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(d)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)
}

// csvHeaders prepara una descarga CSV.
func csvHeaders(w http.ResponseWriter, name string) {
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Cache-Control", "no-store")
}

// HandleEntitiesImport godoc
//
//	@Summary		Importar inventario desde CSV BH.*
//	@Description	Atómico: crea ubicaciones y etiquetas jerárquicas, actualiza por BH.import_ref sin tocar el Asset ID y enlaza BH.parent_import_ref en una segunda pasada.
//	@Tags			Entities
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			csv	formData	file	true	"Fichero CSV"
//	@Success		200	{object}	ImportResultResponse
//	@Failure		400	{object}	web.ErrorBody
//	@Security		Bearer
//	@Router			/v1/entities/import [post]
func (c *Controller) HandleEntitiesImport(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	defer cleanupForm(r)
	f, _, err := c.formFile(r, "csv")
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	res, err := c.Transfer.ImportCSV(r.Context(), a, f)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, ImportResultResponse{Created: res.Created, Updated: res.Updated})
	return nil
}

// HandleEntitiesExport godoc
//
//	@Summary		Exportar inventario a CSV BH.*
//	@Description	Celdas neutralizadas contra CSV formula injection (=, +, -, @, tabulador, retorno de carro).
//	@Tags			Entities
//	@Produce		text/csv
//	@Success		200
//	@Security		Bearer
//	@Router			/v1/entities/export [get]
func (c *Controller) HandleEntitiesExport(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	// Se genera en memoria para poder responder con un error uniforme si falla.
	var buf bytes.Buffer
	if err := c.Transfer.ExportCSV(r.Context(), a, &buf); err != nil {
		return err
	}
	csvHeaders(w, "bravohome-inventory.csv")
	_, _ = w.Write(buf.Bytes())
	return nil
}

// HandleBillOfMaterials godoc
//
//	@Summary	Lista de materiales valorada (CSV)
//	@Tags		Reporting
//	@Produce	text/csv
//	@Success	200
//	@Security	Bearer
//	@Router		/v1/reporting/bill-of-materials [get]
func (c *Controller) HandleBillOfMaterials(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := c.Transfer.BillOfMaterials(r.Context(), a, &buf); err != nil {
		return err
	}
	csvHeaders(w, "bravohome-bill-of-materials.csv")
	_, _ = w.Write(buf.Bytes())
	return nil
}

// HandleExportCreate godoc
//
//	@Summary	Iniciar un backup ZIP de la colección
//	@Tags		Group
//	@Produce	json
//	@Success	202	{object}	ExportResponse
//	@Security	Bearer
//	@Router		/v1/group/exports [post]
func (c *Controller) HandleExportCreate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	job, err := c.Transfer.StartExport(r.Context(), a)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusAccepted, exportResponse(job))
	return nil
}

// HandleExportsList godoc
//
//	@Summary	Trabajos de backup y restauración
//	@Tags		Group
//	@Produce	json
//	@Success	200	{array}	ExportResponse
//	@Security	Bearer
//	@Router		/v1/group/exports [get]
func (c *Controller) HandleExportsList(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	jobs, err := c.Transfer.ListJobs(r.Context(), a)
	if err != nil {
		return err
	}
	res := make([]ExportResponse, len(jobs))
	for i, j := range jobs {
		res[i] = exportResponse(j)
	}
	web.JSON(w, http.StatusOK, res)
	return nil
}

// HandleExportGet godoc
//
//	@Summary	Estado de un trabajo
//	@Tags		Group
//	@Produce	json
//	@Param		id	path		string	true	"ID del trabajo"
//	@Success	200	{object}	ExportResponse
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/group/exports/{id} [get]
func (c *Controller) HandleExportGet(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	job, err := c.Transfer.GetJob(r.Context(), a, id)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, exportResponse(job))
	return nil
}

// HandleExportDownload godoc
//
//	@Summary	Descargar el ZIP de un backup terminado
//	@Tags		Group
//	@Produce	application/zip
//	@Param		id	path	string	true	"ID del trabajo"
//	@Success	200
//	@Failure	404	{object}	web.ErrorBody
//	@Failure	409	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/group/exports/{id}/download [get]
func (c *Controller) HandleExportDownload(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	extendDeadlines(w, LongTransferTimeout)
	d, rc, err := c.Transfer.DownloadExport(r.Context(), a, id)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": d.FileName}))
	h.Set("Cache-Control", "no-store")
	if d.Size > 0 {
		h.Set("Content-Length", strconv.FormatInt(d.Size, 10))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
	return nil
}

// HandleExportDelete godoc
//
//	@Summary	Borrar un trabajo terminado y su ZIP
//	@Tags		Group
//	@Param		id	path	string	true	"ID del trabajo"
//	@Success	204
//	@Failure	404	{object}	web.ErrorBody
//	@Failure	409	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/group/exports/{id} [delete]
func (c *Controller) HandleExportDelete(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.Transfer.DeleteJob(r.Context(), a, id); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// HandleGroupImport godoc
//
//	@Summary		Restaurar un backup ZIP
//	@Description	Solo el propietario. 409 si la colección ya tiene artículos. La restauración es asíncrona y valida manifest, rutas (anti Zip Slip) y tamaños (anti Zip Bomb).
//	@Tags			Group
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			file	formData	file	true	"Backup .zip"
//	@Success		202		{object}	ExportResponse
//	@Failure		403		{object}	web.ErrorBody
//	@Failure		409		{object}	web.ErrorBody
//	@Failure		413		{object}	web.ErrorBody
//	@Security		Bearer
//	@Router			/v1/group/import [post]
func (c *Controller) HandleGroupImport(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	if err := a.RequireOwner(); err != nil { // validación temprana en el handler
		return err
	}
	extendDeadlines(w, LongTransferTimeout)
	defer cleanupForm(r)
	f, _, err := c.formFile(r, "file")
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	job, err := c.Transfer.StartImport(r.Context(), a, f)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusAccepted, exportResponse(job))
	return nil
}
