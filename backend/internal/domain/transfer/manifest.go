package transfer

import (
	"fmt"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

// AppName identifica a BravoHome en el manifest de un backup.
const AppName = "BravoHome"

// Manifest es el contenido de manifest.json en la raíz de un backup ZIP.
type Manifest struct {
	SchemaVersion int
	App           string
	AppVersion    string
	CreatedAt     time.Time
	// Counts es el número de filas por tabla; al restaurar se comprueba que
	// coincide con los datos leídos (integridad, NIST CSF Recover).
	Counts map[string]int
	// Blobs son las rutas relativas de los ficheros incluidos.
	Blobs []string
}

// NewManifest crea el manifest de una instantánea relativizada.
func NewManifest(s *Snapshot, appVersion string, now time.Time) Manifest {
	return Manifest{
		SchemaVersion: SchemaVersion, App: AppName, AppVersion: appVersion, CreatedAt: now,
		Counts: s.Counts(), Blobs: s.BlobKeys(),
	}
}

// Check valida el manifest frente a la instantánea leída del backup.
func (m *Manifest) Check(s *Snapshot) error {
	if m.App != AppName {
		return domain.NewValidation("manifest", "is not a BravoHome backup")
	}
	if m.SchemaVersion != SchemaVersion {
		return domain.NewValidation("manifest", fmt.Sprintf("unsupported schema version %d", m.SchemaVersion))
	}
	for table, n := range s.Counts() {
		if m.Counts[table] != n {
			return domain.NewValidation("manifest", "row counts do not match the backup contents")
		}
	}
	for _, k := range m.Blobs {
		if !ValidBlobKey(k) {
			return domain.NewValidation("manifest", "contains an invalid blob path")
		}
	}
	return nil
}
