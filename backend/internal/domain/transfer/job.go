// Package transfer modela los trabajos asíncronos de exportación (backup ZIP)
// e importación (restauración) de una colección.
package transfer

import (
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// SchemaVersion es la versión del manifest.json de los backups.
const SchemaVersion = 1

// Retention es el tiempo tras el que se purgan los trabajos terminados.
const Retention = 7 * 24 * time.Hour

// MaxErrorLength limita el mensaje de error guardado.
const MaxErrorLength = 1000

// Kind indica si el trabajo exporta o importa.
type Kind string

const (
	KindExport Kind = "export"
	KindImport Kind = "import"
)

// Status es el estado del trabajo.
type Status string

const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

// Job es un trabajo de exportación o importación.
//
// Máquina de estados:
//
//	pending -> running -> completed
//	pending|running -> failed
//
// completed y failed son terminales; tras Retention se purgan.
type Job struct {
	ID           vo.ID
	GroupID      vo.TenantID
	Kind         Kind
	Status       Status
	Progress     int
	ArtifactPath string
	SizeBytes    int64
	Error        string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NewJob crea un trabajo pendiente.
func NewJob(group vo.TenantID, kind Kind, now time.Time) (Job, error) {
	if group.IsZero() {
		return Job{}, domain.NewValidation("groupId", "is required")
	}
	if kind != KindExport && kind != KindImport {
		return Job{}, domain.NewValidation("kind", "must be export or import")
	}
	return Job{ID: vo.NewID(), GroupID: group, Kind: kind, Status: StatusPending, CreatedAt: now, UpdatedAt: now}, nil
}

// IsTerminal indica si el trabajo ya terminó.
func (j *Job) IsTerminal() bool { return j.Status == StatusCompleted || j.Status == StatusFailed }

// Start pasa de pending a running.
func (j *Job) Start(now time.Time) error {
	if j.Status != StatusPending {
		return domain.ErrConflict
	}
	j.Status, j.Progress, j.UpdatedAt = StatusRunning, 0, now
	return nil
}

// Report actualiza el progreso (0..99) de un trabajo en curso. El progreso no
// retrocede.
func (j *Job) Report(progress int, now time.Time) error {
	if j.Status != StatusRunning {
		return domain.ErrConflict
	}
	j.Progress = max(j.Progress, min(max(progress, 0), 99))
	j.UpdatedAt = now
	return nil
}

// Complete termina con éxito. Una exportación exige artefacto.
func (j *Job) Complete(artifactPath string, size int64, now time.Time) error {
	if j.Status != StatusRunning {
		return domain.ErrConflict
	}
	if j.Kind == KindExport && artifactPath == "" {
		return domain.NewValidation("artifactPath", "is required for exports")
	}
	j.Status, j.Progress, j.ArtifactPath, j.SizeBytes, j.UpdatedAt = StatusCompleted, 100, artifactPath, size, now
	return nil
}

// Fail termina con error. El mensaje se trunca y no debe contener secretos.
func (j *Job) Fail(reason string, now time.Time) error {
	if j.IsTerminal() {
		return domain.ErrConflict
	}
	if r := []rune(reason); len(r) > MaxErrorLength {
		reason = string(r[:MaxErrorLength])
	}
	j.Status, j.Error, j.UpdatedAt = StatusFailed, reason, now
	return nil
}

// Downloadable indica si el artefacto se puede descargar.
func (j *Job) Downloadable() bool {
	return j.Kind == KindExport && j.Status == StatusCompleted && j.ArtifactPath != ""
}

// Purgeable indica si el trabajo terminado superó la retención.
func (j *Job) Purgeable(now time.Time) bool {
	return j.IsTerminal() && now.Sub(j.UpdatedAt) > Retention
}
