package usecases

import (
	"context"
	"errors"
	"slices"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	"github.com/yedi2309/bravohome-ai/backend/internal/shared"
)

// DefaultSearchLimit es el máximo de coincidencias de texto libre que se
// pasan como restricción al listado de entidades.
const DefaultSearchLimit = 1000

// CollectionDeps agrupa los puertos de los casos de uso sobre los datos de
// una colección (entidades, taxonomía y mantenimiento). Attachments, Blobs,
// Events, Notify y Audit pueden ser nil.
type CollectionDeps struct {
	UoW         out.UnitOfWork
	Entities    out.EntityRepository
	EntityTypes out.EntityTypeRepository
	Tags        out.TagRepository
	Templates   out.TemplateRepository
	Maintenance out.MaintenanceRepository
	Notifiers   out.NotifierRepository
	Attachments out.AttachmentRepository
	Search      out.SearchEngine
	// Blobs permite borrar los ficheros que quedan sin referencia al borrar
	// entidades.
	Blobs out.BlobStore

	Events out.EventPublisher
	Notify out.NotificationSender
	Audit  out.SecurityAuditLogger
	Clock  out.Clock
}

// CollectionOptions reflejan BRAVOHOME_OPTIONS_*.
type CollectionOptions struct {
	AutoIncrementAssetID bool
	// SearchLimit acota las coincidencias del motor de búsqueda (0 = 1000).
	SearchLimit int
}

func (d *CollectionDeps) check() error {
	if d.UoW == nil || d.Entities == nil || d.EntityTypes == nil || d.Tags == nil || d.Templates == nil ||
		d.Maintenance == nil || d.Notifiers == nil || d.Search == nil {
		return errors.New("usecases: incomplete collection dependencies")
	}
	return nil
}

// publish difunde un evento a la colección si hay bus.
func (d *CollectionDeps) publish(tenant vo.TenantID, topics ...out.Topic) {
	if d.Events == nil {
		return
	}
	for _, t := range topics {
		d.Events.Publish(out.Event{Topic: t, Tenant: tenant})
	}
}

// entityTopics devuelve los temas de una mutación de entidad.
func entityTopics(isLocation bool) []out.Topic {
	if isLocation {
		return []out.Topic{out.TopicEntityMutation, out.TopicLocationMutation}
	}
	return []out.Topic{out.TopicEntityMutation}
}

// typeMap carga los tipos de la colección indexados por ID.
func (d *CollectionDeps) typeMap(ctx context.Context, tenant vo.TenantID) (map[vo.ID]entity.EntityType, error) {
	types, err := d.EntityTypes.List(ctx, tenant)
	if err != nil {
		return nil, err
	}
	m := make(map[vo.ID]entity.EntityType, len(types))
	for _, t := range types {
		m[t.ID] = t
	}
	return m, nil
}

// entityType carga un tipo; si no existe en la colección es un error de
// validación del campo, no un 404 de la ruta.
func (d *CollectionDeps) entityType(ctx context.Context, tenant vo.TenantID, id vo.ID) (entity.EntityType, error) {
	t, err := d.EntityTypes.FindByID(ctx, tenant, id)
	if isNotFound(err) || id.IsZero() {
		return entity.EntityType{}, domain.NewValidation("entityTypeId", "references a record that does not exist in this collection")
	}
	return t, err
}

// checkPlacement valida padre y override de ubicación contra la jerarquía
// real de la colección. Con checkCycle comprueba además que el padre no
// sea un descendiente de self.
func (d *CollectionDeps) checkPlacement(ctx context.Context, tenant vo.TenantID, self vo.ID, parentID, locationID *vo.ID, checkCycle bool) error {
	var ids []vo.ID
	if parentID != nil {
		ids = append(ids, *parentID)
	}
	if locationID != nil {
		ids = append(ids, *locationID)
	}
	if len(ids) == 0 {
		return nil
	}
	nodes, err := d.Entities.Nodes(ctx, tenant, ids)
	if err != nil {
		return err
	}
	byID := make(map[vo.ID]entity.Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	var v domain.Validator
	var parent, loc *entity.Node
	if parentID != nil {
		if n, ok := byID[*parentID]; ok {
			parent = &n
		} else {
			v.Add("parentId", "references a record that does not exist in this collection")
		}
	}
	if locationID != nil {
		if n, ok := byID[*locationID]; ok {
			loc = &n
		} else {
			v.Add("locationId", "references a record that does not exist in this collection")
		}
	}
	if err := v.Err(); err != nil {
		return err
	}
	if err := entity.CheckPlacement(self, parent, loc); err != nil {
		return err
	}
	if checkCycle && parent != nil {
		anc, err := d.Entities.Ancestors(ctx, tenant, parent.ID)
		if err != nil {
			return err
		}
		return entity.CheckNoCycle(self, append([]vo.ID{parent.ID}, anc...))
	}
	return nil
}

// createEntity asigna Asset ID si procede, valida, persiste la entidad y
// sus etiquetas. Debe llamarse dentro de una transacción.
func (d *CollectionDeps) createEntity(ctx context.Context, tenant vo.TenantID, e entity.Entity, tagIDs []vo.ID, autoAsset bool) (entity.Entity, error) {
	if e.ID.IsZero() {
		e.ID = vo.NewID()
	}
	e.GroupID = tenant
	if err := d.checkPlacement(ctx, tenant, e.ID, e.ParentID, e.LocationID, false); err != nil {
		return entity.Entity{}, err
	}
	if autoAsset && e.AssetID.IsZero() {
		next, err := d.Entities.NextAssetID(ctx, tenant)
		if err != nil {
			return entity.Entity{}, err
		}
		e.AssetID = next
	}
	if err := e.Validate(); err != nil {
		return entity.Entity{}, err
	}
	created, err := d.Entities.Create(ctx, tenant, e)
	if err != nil {
		return entity.Entity{}, err
	}
	if len(tagIDs) > 0 {
		if err := d.Entities.SetTags(ctx, tenant, created.ID, tagIDs); err != nil {
			return entity.Entity{}, err
		}
	}
	return created, nil
}

// fieldsIn convierte los campos de entrada; los que no traen ID reciben uno.
func fieldsIn(in []dto.FieldIn) []entity.Field {
	out := make([]entity.Field, len(in))
	for i, f := range in {
		id := vo.NewID()
		if f.ID != nil && !f.ID.IsZero() {
			id = *f.ID
		}
		out[i] = entity.Field{
			ID: id, Name: f.Name, Description: f.Description, Type: f.Type,
			TextValue: f.TextValue, NumberValue: f.NumberValue, BooleanValue: f.BooleanValue, TimeValue: f.TimeValue,
		}
	}
	return out
}

// fieldsOut es la conversión inversa (plantillas).
func fieldsOut(in []entity.Field) []dto.FieldIn {
	out := make([]dto.FieldIn, len(in))
	for i, f := range in {
		id := f.ID
		out[i] = dto.FieldIn{
			ID: &id, Name: f.Name, Description: f.Description, Type: f.Type,
			TextValue: f.TextValue, NumberValue: f.NumberValue, BooleanValue: f.BooleanValue, TimeValue: f.TimeValue,
		}
	}
	return out
}

// entityNames devuelve el nombre de cada entidad indicada (las que existan
// en la colección), en consultas por lotes.
func (d *CollectionDeps) entityNames(ctx context.Context, tenant vo.TenantID, ids []vo.ID) (map[vo.ID]string, error) {
	names := make(map[vo.ID]string, len(ids))
	ids = slices.Compact(slices.SortedFunc(slices.Values(ids), func(a, b vo.ID) int { return compareIDs(a, b) }))
	for chunk := range slices.Chunk(ids, shared.MaxPageSize) {
		q := dto.EntityQuery{Page: shared.NewPage(1, shared.MaxPageSize), IncludeArchived: true}
		page, _, err := d.Entities.List(ctx, tenant, q, chunk)
		if err != nil {
			return nil, err
		}
		for _, e := range page.Items {
			names[e.ID] = e.Name
		}
	}
	return names, nil
}

func compareIDs(a, b vo.ID) int {
	for i := range a {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// attachmentsOut convierte adjuntos y localiza la foto principal.
func attachmentsOut(as []media.Attachment) (out []dto.AttachmentOut, image, thumb *vo.ID) {
	out = make([]dto.AttachmentOut, 0, len(as))
	for _, a := range as {
		out = append(out, dto.AttachmentOut{
			ID: a.ID, Type: a.Type, Primary: a.Primary, Title: a.Title, MimeType: a.MimeType, ThumbnailID: a.ThumbnailID,
		})
	}
	image, thumb = primaryPhoto(as)
	return out, image, thumb
}

// primaryPhoto elige la foto que representa a la entidad: la marcada como
// principal o, si no hay ninguna, la primera. Comparten la regla la ficha y
// los listados.
func primaryPhoto(as []media.Attachment) (image, thumb *vo.ID) {
	for _, a := range as {
		if a.Type == media.TypePhoto && (image == nil || a.Primary) {
			id := a.ID
			image, thumb = &id, a.ThumbnailID
		}
	}
	return image, thumb
}
