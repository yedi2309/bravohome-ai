package usecases

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// TransferUseCase implementa in.TransferUseCase (UC17): CSV BH.*, lista de
// materiales y backups ZIP asíncronos, y los workers collection_export e
// collection_import.
type TransferUseCase struct {
	d    *CollectionDeps
	m    *MediaDeps
	opts MediaOptions
	auto bool
}

var _ in.TransferUseCase = (*TransferUseCase)(nil)

// NewTransferUseCase crea el caso de uso.
func NewTransferUseCase(d *CollectionDeps, m *MediaDeps, copts CollectionOptions, opts MediaOptions) (*TransferUseCase, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	if err := m.check(); err != nil {
		return nil, err
	}
	opts.defaults()
	return &TransferUseCase{d: d, m: m, opts: opts, auto: copts.AutoIncrementAssetID}, nil
}

func (uc *TransferUseCase) audit(ctx context.Context, ev out.AuditEvent, outcome out.Outcome, actor *vo.ID, tenant vo.TenantID, detail map[string]string) {
	if uc.d.Audit == nil {
		return
	}
	uc.d.Audit.Record(ctx, out.AuditRecord{Event: ev, Actor: actor, Tenant: &tenant, Outcome: outcome, Detail: detail, At: uc.d.Clock.Now()})
}

// --- CSV ------------------------------------------------------------------------------

// ImportCSV importa un CSV BH.* de forma atómica: o se aplican todas las
// filas o ninguna. Crea ubicaciones y etiquetas jerárquicas, actualiza por
// import_ref sin tocar el Asset ID y enlaza parent_import_ref en una segunda
// pasada.
func (uc *TransferUseCase) ImportCSV(ctx context.Context, actor dto.Actor, r io.Reader) (dto.ImportResult, error) {
	if err := memberOf(actor); err != nil {
		return dto.ImportResult{}, err
	}
	rows, err := uc.m.CSV.Read(io.LimitReader(r, uc.opts.MaxUploadBytes+1))
	if err != nil {
		return dto.ImportResult{}, err
	}
	if len(rows) == 0 {
		return dto.ImportResult{}, domain.NewValidation("csv", "has no rows")
	}
	var im *csvImport
	err = uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		idx, err := uc.d.loadIndex(ctx, actor.Tenant)
		if err != nil {
			return err
		}
		im = &csvImport{d: uc.d, tenant: actor.Tenant, idx: idx, autoAsset: uc.auto}
		for _, row := range rows {
			if err := im.importRow(ctx, row); err != nil {
				return lineErr(row.Line, err)
			}
		}
		return im.linkParents(ctx)
	})
	if err != nil {
		return dto.ImportResult{}, err
	}
	uc.d.publish(actor.Tenant, out.TopicEntityMutation, out.TopicLocationMutation)
	if im.tagsMut {
		uc.d.publish(actor.Tenant, out.TopicTagMutation)
	}
	return im.result, nil
}

// ExportCSV escribe el inventario completo (artículos y ubicaciones).
func (uc *TransferUseCase) ExportCSV(ctx context.Context, actor dto.Actor, w io.Writer) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	idx, err := uc.d.loadIndex(ctx, actor.Tenant)
	if err != nil {
		return err
	}
	rows, err := uc.d.exportRows(ctx, actor.Tenant, idx)
	if err != nil {
		return err
	}
	return uc.m.CSV.Write(w, rows)
}

// BillOfMaterials escribe la lista de materiales valorada: artículos no
// archivados ni vendidos, con precio unitario (precio de compra) y total por
// cantidad, ordenados por ubicación y nombre.
func (uc *TransferUseCase) BillOfMaterials(ctx context.Context, actor dto.Actor, w io.Writer) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	idx, err := uc.d.loadIndex(ctx, actor.Tenant)
	if err != nil {
		return err
	}
	var rows []dto.BOMRow
	for _, e := range idx.entities {
		if idx.isLoc[e.TypeID] || e.Archived || e.Sale.IsSold() {
			continue
		}
		qty := e.Quantity
		if qty <= 0 {
			qty = 1
		}
		row := dto.BOMRow{
			AssetID: e.AssetID, Name: e.Name, Manufacturer: e.Manufacturer, ModelNumber: e.ModelNumber,
			Quantity: qty, UnitPrice: e.Purchase.Price, TotalPrice: e.Purchase.Price * qty,
		}
		if loc := entity.ResolveLocation(e.ID, idx.node); loc != nil {
			row.Location = idx.locationPath(*loc)
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b dto.BOMRow) int {
		return cmp.Or(cmp.Compare(pathKey(a.Location), pathKey(b.Location)),
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.AssetID, b.AssetID))
	})
	return uc.m.CSV.WriteBillOfMaterials(w, rows)
}

// --- Trabajos de backup ---------------------------------------------------------------

func exportOut(j transfer.Job) dto.ExportOut {
	return dto.ExportOut{
		ID: j.ID, Kind: j.Kind, Status: j.Status, Progress: j.Progress, SizeBytes: j.SizeBytes,
		Error: j.Error, CreatedAt: j.CreatedAt, UpdatedAt: j.UpdatedAt,
	}
}

func (uc *TransferUseCase) topic(k transfer.Kind) out.Topic {
	if k == transfer.KindImport {
		return out.TopicImportMutation
	}
	return out.TopicExportMutation
}

func (uc *TransferUseCase) enqueue(ctx context.Context, queue string, actor dto.Actor, job transfer.Job) error {
	if uc.m.Queue == nil {
		return ErrFeatureUnavailable
	}
	payload, _ := json.Marshal(dto.TransferJob{Tenant: actor.Tenant.ID(), JobID: job.ID, Actor: actor.UserID})
	return uc.m.Queue.Enqueue(ctx, queue, payload)
}

// StartExport crea un trabajo de exportación pendiente y lo encola (202).
func (uc *TransferUseCase) StartExport(ctx context.Context, actor dto.Actor) (dto.ExportOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.ExportOut{}, err
	}
	job, err := transfer.NewJob(actor.Tenant, transfer.KindExport, uc.d.Clock.Now())
	if err != nil {
		return dto.ExportOut{}, err
	}
	if err := uc.m.Exports.Create(ctx, actor.Tenant, job); err != nil {
		return dto.ExportOut{}, err
	}
	if err := uc.enqueue(ctx, out.QueueCollectionExport, actor, job); err != nil {
		_ = uc.m.Exports.Delete(ctx, actor.Tenant, job.ID)
		return dto.ExportOut{}, err
	}
	uc.audit(ctx, out.AuditExportCreated, out.OutcomeSuccess, &actor.UserID, actor.Tenant, map[string]string{"job": job.ID.String()})
	uc.d.publish(actor.Tenant, out.TopicExportMutation)
	return exportOut(job), nil
}

// StartImport guarda el ZIP subido y encola su restauración. Solo el
// propietario puede restaurar, nunca en modo demo y solo en una colección
// sin artículos (409).
func (uc *TransferUseCase) StartImport(ctx context.Context, actor dto.Actor, zip io.Reader) (dto.ExportOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.ExportOut{}, err
	}
	if err := actor.RequireOwner(); err != nil {
		uc.audit(ctx, out.AuditImportStarted, out.OutcomeDenied, &actor.UserID, actor.Tenant, map[string]string{"reason": "not owner"})
		return dto.ExportOut{}, err
	}
	if uc.opts.Demo {
		return dto.ExportOut{}, domain.ErrForbidden
	}
	has, err := uc.m.Groups.HasUserData(ctx, actor.Tenant)
	if err != nil {
		return dto.ExportOut{}, err
	}
	if has {
		return dto.ExportOut{}, domain.ErrConflict
	}
	job, err := transfer.NewJob(actor.Tenant, transfer.KindImport, uc.d.Clock.Now())
	if err != nil {
		return dto.ExportOut{}, err
	}
	key := transfer.ImportKey(actor.Tenant, job.ID)
	if err := uc.m.Blobs.Put(ctx, key, zip, "application/zip"); err != nil {
		return dto.ExportOut{}, err
	}
	job.ArtifactPath = key
	if err := uc.m.Exports.Create(ctx, actor.Tenant, job); err != nil {
		_ = uc.m.Blobs.Delete(ctx, key)
		return dto.ExportOut{}, err
	}
	if err := uc.enqueue(ctx, out.QueueCollectionImport, actor, job); err != nil {
		_ = uc.m.Exports.Delete(ctx, actor.Tenant, job.ID)
		_ = uc.m.Blobs.Delete(ctx, key)
		return dto.ExportOut{}, err
	}
	uc.audit(ctx, out.AuditImportStarted, out.OutcomeSuccess, &actor.UserID, actor.Tenant, map[string]string{"job": job.ID.String()})
	uc.d.publish(actor.Tenant, out.TopicImportMutation)
	return exportOut(job), nil
}

// ListJobs lista los trabajos de la colección.
func (uc *TransferUseCase) ListJobs(ctx context.Context, actor dto.Actor) ([]dto.ExportOut, error) {
	if err := memberOf(actor); err != nil {
		return nil, err
	}
	jobs, err := uc.m.Exports.List(ctx, actor.Tenant)
	if err != nil {
		return nil, err
	}
	res := make([]dto.ExportOut, len(jobs))
	for i, j := range jobs {
		res[i] = exportOut(j)
	}
	return res, nil
}

// GetJob devuelve un trabajo.
func (uc *TransferUseCase) GetJob(ctx context.Context, actor dto.Actor, id vo.ID) (dto.ExportOut, error) {
	if err := memberOf(actor); err != nil {
		return dto.ExportOut{}, err
	}
	j, err := uc.m.Exports.FindByID(ctx, actor.Tenant, id)
	if err != nil {
		return dto.ExportOut{}, err
	}
	return exportOut(j), nil
}

// DownloadExport abre el ZIP de una exportación terminada.
func (uc *TransferUseCase) DownloadExport(ctx context.Context, actor dto.Actor, id vo.ID) (dto.ExportDownload, io.ReadCloser, error) {
	if err := memberOf(actor); err != nil {
		return dto.ExportDownload{}, nil, err
	}
	j, err := uc.m.Exports.FindByID(ctx, actor.Tenant, id)
	if err != nil {
		return dto.ExportDownload{}, nil, err
	}
	if !j.Downloadable() {
		return dto.ExportDownload{}, nil, domain.ErrConflict
	}
	if j.ArtifactPath != transfer.ExportKey(actor.Tenant, j.ID) {
		return dto.ExportDownload{}, nil, domain.ErrNotFound
	}
	rc, err := uc.m.Blobs.Get(ctx, j.ArtifactPath)
	if err != nil {
		return dto.ExportDownload{}, nil, err
	}
	uc.audit(ctx, out.AuditExportDownloaded, out.OutcomeSuccess, &actor.UserID, actor.Tenant, map[string]string{"job": j.ID.String()})
	name := fmt.Sprintf("bravohome-backup-%s.zip", j.CreatedAt.UTC().Format("20060102-150405"))
	return dto.ExportDownload{FileName: name, Size: j.SizeBytes}, rc, nil
}

// DeleteJob borra un trabajo terminado y su artefacto.
func (uc *TransferUseCase) DeleteJob(ctx context.Context, actor dto.Actor, id vo.ID) error {
	if err := memberOf(actor); err != nil {
		return err
	}
	j, err := uc.m.Exports.FindByID(ctx, actor.Tenant, id)
	if err != nil {
		return err
	}
	if !j.IsTerminal() {
		return domain.ErrConflict
	}
	if err := uc.purgeJob(ctx, j); err != nil {
		return err
	}
	uc.d.publish(actor.Tenant, uc.topic(j.Kind))
	return nil
}

// purgeJob borra el artefacto (si es de la colección) y el registro.
func (uc *TransferUseCase) purgeJob(ctx context.Context, j transfer.Job) error {
	if j.ArtifactPath != "" && strings.HasPrefix(j.ArtifactPath, j.GroupID.String()+"/") {
		if err := uc.m.Blobs.Delete(ctx, j.ArtifactPath); err != nil {
			return err
		}
	}
	return uc.m.Exports.Delete(ctx, j.GroupID, j.ID)
}

// --- Workers -----------------------------------------------------------------------------

// jobRun gestiona el estado de un trabajo en curso.
type jobRun struct {
	uc     *TransferUseCase
	tenant vo.TenantID
	mu     sync.Mutex
	job    transfer.Job
	last   int
}

// begin carga el trabajo y lo pasa a running. ok es false si el mensaje está
// repetido (el trabajo ya no está pendiente).
func (uc *TransferUseCase) begin(ctx context.Context, msg dto.TransferJob, kind transfer.Kind) (*jobRun, bool, error) {
	tenant, err := vo.NewTenantID(msg.Tenant)
	if err != nil {
		return nil, false, err
	}
	j, err := uc.m.Exports.FindByID(ctx, tenant, msg.JobID)
	if isNotFound(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if j.Kind != kind || j.Status != transfer.StatusPending {
		return nil, false, nil
	}
	if err := j.Start(uc.d.Clock.Now()); err != nil {
		return nil, false, nil
	}
	run := &jobRun{uc: uc, tenant: tenant, job: j}
	return run, true, run.save(ctx)
}

func (r *jobRun) save(ctx context.Context) error {
	if err := r.uc.m.Exports.Save(ctx, r.tenant, r.job); err != nil {
		return err
	}
	r.uc.d.publish(r.tenant, r.uc.topic(r.job.Kind))
	return nil
}

// progress guarda el avance cada 5 puntos para no saturar la base de datos.
func (r *jobRun) progress(ctx context.Context, p int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p < r.last+5 {
		return
	}
	if r.job.Report(p, r.uc.d.Clock.Now()) == nil {
		r.last = p
		_ = r.save(ctx)
	}
}

// fail marca el trabajo como fallido con un motivo apto para el usuario.
func (r *jobRun) fail(ctx context.Context, err error) error {
	reason := "internal error"
	var ve *domain.ValidationError
	switch {
	case errors.As(err, &ve):
		reason = ve.Error()
	case errors.Is(err, domain.ErrConflict):
		reason = "the collection already has items"
	case errors.Is(err, out.ErrTooLarge):
		reason = "the backup exceeds the size limits"
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_ = r.job.Fail(reason, r.uc.d.Clock.Now())
	_ = r.save(context.WithoutCancel(ctx))
	return err
}

// RunExport genera el ZIP: vuelca las 10 tablas, las relativiza y escribe
// tablas y blobs en streaming hacia el almacenamiento.
func (uc *TransferUseCase) RunExport(ctx context.Context, msg dto.TransferJob) error {
	run, ok, err := uc.begin(ctx, msg, transfer.KindExport)
	if err != nil || !ok {
		return err
	}
	tenant := run.tenant
	snap, err := uc.m.Snapshots.Dump(ctx, tenant)
	if err == nil {
		err = snap.Relativize(tenant)
	}
	if err != nil {
		return run.fail(ctx, err)
	}
	run.progress(ctx, 10)
	manifest := transfer.NewManifest(&snap, uc.opts.AppVersion, uc.d.Clock.Now())
	key := transfer.ExportKey(tenant, run.job.ID)
	open := func(ctx context.Context, rel string) (io.ReadCloser, error) {
		return uc.m.Blobs.Get(ctx, tenant.String()+"/"+rel)
	}
	pr, pw := io.Pipe()
	counter := &countingWriter{w: pw}
	putErr := make(chan error, 1)
	go func() {
		err := uc.m.Blobs.Put(ctx, key, pr, "application/zip")
		_ = pr.CloseWithError(err)
		putErr <- err
	}()
	werr := uc.m.Archive.Write(ctx, counter, manifest, snap, open, func(done, total int) {
		run.progress(ctx, 10+done*89/max(total, 1))
	})
	_ = pw.CloseWithError(werr)
	if perr := <-putErr; werr == nil {
		werr = perr
	}
	if werr != nil {
		_ = uc.m.Blobs.Delete(context.WithoutCancel(ctx), key)
		return run.fail(ctx, werr)
	}
	run.mu.Lock()
	err = run.job.Complete(key, counter.n, uc.d.Clock.Now())
	run.mu.Unlock()
	if err != nil {
		return run.fail(ctx, err)
	}
	return run.save(ctx)
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// RunImport restaura un ZIP: lo valida (manifest, anti Zip Slip/Bomb),
// remapea todos los UUID, copia los blobs verificando su hash BLAKE3 y
// restaura las 10 tablas en una transacción.
func (uc *TransferUseCase) RunImport(ctx context.Context, msg dto.TransferJob) error {
	run, ok, err := uc.begin(ctx, msg, transfer.KindImport)
	if err != nil || !ok {
		return err
	}
	tenant := run.tenant
	err = uc.restore(ctx, run, msg.Actor)
	_ = uc.m.Blobs.Delete(context.WithoutCancel(ctx), run.job.ArtifactPath)
	if err != nil {
		uc.audit(ctx, out.AuditImportFailed, out.OutcomeFailure, &msg.Actor, tenant, map[string]string{"job": run.job.ID.String()})
		return run.fail(ctx, err)
	}
	run.mu.Lock()
	err = run.job.Complete("", 0, uc.d.Clock.Now())
	run.mu.Unlock()
	if err != nil {
		return run.fail(ctx, err)
	}
	if err := run.save(ctx); err != nil {
		return err
	}
	uc.d.publish(tenant, out.TopicEntityMutation, out.TopicLocationMutation, out.TopicTagMutation)
	_ = uc.d.Search.IndexGroup(ctx, tenant)
	return nil
}

func (uc *TransferUseCase) restore(ctx context.Context, run *jobRun, actorID vo.ID) error {
	tenant := run.tenant
	if actorID.IsZero() {
		return domain.NewValidation("actor", "is required")
	}
	if has, err := uc.m.Groups.HasUserData(ctx, tenant); err != nil {
		return err
	} else if has {
		return domain.ErrConflict
	}
	if !strings.HasPrefix(run.job.ArtifactPath, tenant.String()+"/imports/") {
		return domain.ErrNotFound
	}
	rc, err := uc.m.Blobs.Get(ctx, run.job.ArtifactPath)
	if err != nil {
		return err
	}
	backup, err := uc.m.Archive.Open(ctx, rc)
	_ = rc.Close()
	if err != nil {
		return err
	}
	defer func() { _ = backup.Close() }()
	run.progress(ctx, 10)
	snap := backup.Snapshot()
	remapped, err := snap.Remap(tenant, actorID, vo.NewID)
	if err != nil {
		return err
	}
	keys := backup.Manifest().Blobs
	for i, rel := range keys {
		if err := uc.copyBlob(ctx, backup, tenant, rel); err != nil {
			return err
		}
		run.progress(ctx, 10+(i+1)*80/max(len(keys), 1))
	}
	return uc.d.UoW.WithinTx(ctx, func(ctx context.Context) error {
		return uc.m.Snapshots.Restore(ctx, tenant, remapped)
	})
}

// copyBlob copia un blob del backup a la colección. Los documentos se
// direccionan por BLAKE3: se verifica que el contenido coincide con su
// nombre antes de guardarlo (integridad del backup).
func (uc *TransferUseCase) copyBlob(ctx context.Context, b out.Backup, tenant vo.TenantID, rel string) error {
	dest := tenant.String() + "/" + rel
	if ok, err := uc.m.Blobs.Exists(ctx, dest); err != nil {
		return err
	} else if ok {
		return nil
	}
	if hash, ok := strings.CutPrefix(rel, "documents/"); ok {
		r, err := b.OpenBlob(rel)
		if err != nil {
			return err
		}
		got, _, err := uc.m.Hasher.Hash(r)
		_ = r.Close()
		if err != nil {
			return err
		}
		if got != hash {
			return domain.NewValidation("file", "invalid backup: blob content does not match its hash")
		}
	}
	r, err := b.OpenBlob(rel)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	return uc.m.Blobs.Put(ctx, dest, r, blobMime(rel))
}

// blobMime es el Content-Type con que se guarda un blob restaurado. Los
// adjuntos guardan su tipo en la base de datos; el del blob es informativo.
func blobMime(rel string) string {
	switch {
	case strings.HasSuffix(rel, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(rel, ".png"):
		return "image/png"
	case strings.HasSuffix(rel, ".jpg"):
		return "image/jpeg"
	case strings.HasSuffix(rel, ".webp"):
		return "image/webp"
	case strings.HasSuffix(rel, ".gif"):
		return "image/gif"
	}
	return "application/octet-stream"
}
