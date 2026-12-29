package repo

import (
	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/persistence/ent/gen"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
)

// Repositories agrupa la UnitOfWork y los 14 repositorios, listos para
// cablearse en el Composition Root.
type Repositories struct {
	UoW            out.UnitOfWork
	Users          out.UserRepository
	Tokens         out.TokenRepository
	APIKeys        out.APIKeyRepository
	Groups         out.GroupRepository
	Invitations    out.InvitationRepository
	Entities       out.EntityRepository
	EntityTypes    out.EntityTypeRepository
	Tags           out.TagRepository
	Templates      out.TemplateRepository
	Attachments    out.AttachmentRepository
	Maintenance    out.MaintenanceRepository
	Notifiers      out.NotifierRepository
	Exports        out.ExportRepository
	LabelTemplates out.LabelTemplateRepository
	// AICredentials guarda las claves de IA cifradas de cada usuario (ADR-021).
	AICredentials out.AICredentialRepository
	// Statistics es de solo lectura (agregados de GET /groups/statistics*).
	Statistics out.StatisticsRepository
	// Snapshots lee y restaura la colección entera (backups ZIP).
	Snapshots out.SnapshotRepository
}

// New crea los repositorios sobre un cliente Ent. dialect es "sqlite3" o
// "postgres" y solo afecta a las consultas SQL en crudo (CTE, agregados).
func New(client *gen.Client, dialect string) *Repositories {
	b := &base{client: client, dialect: dialect}
	return &Repositories{
		UoW:            &unitOfWork{b},
		Users:          &userRepo{b},
		Tokens:         &tokenRepo{b},
		APIKeys:        &apiKeyRepo{b},
		Groups:         &groupRepo{b},
		Invitations:    &invitationRepo{b},
		Entities:       &entityRepo{b},
		EntityTypes:    &entityTypeRepo{b},
		Tags:           &tagRepo{b},
		Templates:      &templateRepo{b},
		Attachments:    &attachmentRepo{b},
		Maintenance:    &maintenanceRepo{b},
		Notifiers:      &notifierRepo{b},
		Exports:        &exportRepo{b},
		LabelTemplates: &labelTemplateRepo{b},
		AICredentials:  &aiCredentialRepo{b},
		Statistics:     &statisticsRepo{b},
		Snapshots:      &snapshotRepo{b},
	}
}
