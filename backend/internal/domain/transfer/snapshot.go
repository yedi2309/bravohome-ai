package transfer

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// Límites de una instantánea importada (OWASP API4: consumo de recursos).
const (
	MaxSnapshotEntities    = 200_000
	MaxSnapshotRecords     = 1_000_000
	MaxSnapshotAttachments = 200_000
)

// Tables son las 10 tablas de una colección que viajan en un backup, en el
// orden topológico en que se restauran.
var Tables = []string{
	"entity_types", "tags", "entities", "entity_fields", "tag_entities",
	"entity_templates", "template_fields", "attachments", "maintenance_entries", "label_templates",
}

// TagLink es una fila de la tabla M:N tag_entities.
type TagLink struct {
	EntityID vo.ID
	TagID    vo.ID
}

// Snapshot es el contenido completo de una colección: las 10 tablas de
// Tables. Los campos personalizados viajan dentro de su entidad o plantilla.
//
// Las rutas de blobs (Attachment.Path) son relativas a la colección
// ("documents/<hash>") mientras la instantánea está fuera de la base de
// datos; Relativize y Remap convierten entre ambas formas.
type Snapshot struct {
	EntityTypes    []entity.EntityType
	Entities       []entity.Entity
	Tags           []taxonomy.Tag
	TagLinks       []TagLink
	Templates      []taxonomy.EntityTemplate
	Attachments    []media.Attachment
	Maintenance    []maintenance.Entry
	LabelTemplates []labeling.LabelTemplate
}

// Counts devuelve el número de filas por tabla (para el manifest).
func (s *Snapshot) Counts() map[string]int {
	fields, tfields := 0, 0
	for i := range s.Entities {
		fields += len(s.Entities[i].Fields)
	}
	for i := range s.Templates {
		tfields += len(s.Templates[i].Fields)
	}
	return map[string]int{
		"entity_types": len(s.EntityTypes), "tags": len(s.Tags), "entities": len(s.Entities),
		"entity_fields": fields, "tag_entities": len(s.TagLinks), "entity_templates": len(s.Templates),
		"template_fields": tfields, "attachments": len(s.Attachments), "maintenance_entries": len(s.Maintenance),
		"label_templates": len(s.LabelTemplates),
	}
}

// relBlobRe son las únicas rutas relativas de blobs admitidas: contenido
// direccionado por hash BLAKE3 (documents) o SHA-256 (icons). Así una ruta
// manipulada en un backup no puede salirse de la colección (Zip Slip).
var relBlobRe = regexp.MustCompile(`^(?:documents/[a-f0-9]{64}|icons/[a-f0-9]{64}\.(?:svg|png|jpg|webp|gif))$`)

// ValidBlobKey indica si key es una ruta de blob relativa válida.
func ValidBlobKey(key string) bool { return relBlobRe.MatchString(key) }

// DocumentKey devuelve la clave absoluta de un documento de la colección.
func DocumentKey(group vo.TenantID, hash string) string {
	return group.String() + "/documents/" + hash
}

// IconKey devuelve la clave absoluta de un icono personalizado.
func IconKey(group vo.TenantID, file string) string {
	return group.String() + "/icons/" + file
}

// ExportKey devuelve la clave del ZIP de una exportación.
func ExportKey(group vo.TenantID, job vo.ID) string {
	return group.String() + "/exports/" + job.String() + ".zip"
}

// ImportKey devuelve la clave del ZIP subido para una importación.
func ImportKey(group vo.TenantID, job vo.ID) string {
	return group.String() + "/imports/" + job.String() + ".zip"
}

// Relativize convierte las rutas absolutas de los adjuntos de group en
// rutas relativas. Una ruta fuera de la colección es un error: nunca se
// exportan blobs de otra colección.
func (s *Snapshot) Relativize(group vo.TenantID) error {
	prefix := group.String() + "/"
	for i := range s.Attachments {
		if s.Attachments[i].MimeType == media.ExternalLinkMime {
			continue
		}
		rel, ok := strings.CutPrefix(s.Attachments[i].Path, prefix)
		if !ok || !ValidBlobKey(rel) {
			return fmt.Errorf("transfer: attachment %s has a path outside the collection", s.Attachments[i].ID)
		}
		s.Attachments[i].Path = rel
	}
	return nil
}

// BlobKeys devuelve las rutas relativas de todos los blobs que referencia la
// instantánea relativizada (adjuntos e iconos personalizados), sin repetir.
func (s *Snapshot) BlobKeys() []string {
	set := map[string]struct{}{}
	for _, a := range s.Attachments {
		if a.MimeType != media.ExternalLinkMime {
			set[a.Path] = struct{}{}
		}
	}
	icon := func(r vo.IconRef) {
		if f, ok := r.CustomFile(); ok {
			set["icons/"+f] = struct{}{}
		}
	}
	for _, t := range s.EntityTypes {
		icon(t.Icon)
	}
	for _, e := range s.Entities {
		icon(e.Icon)
	}
	for _, t := range s.Tags {
		icon(t.Icon)
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// idMap asigna un ID nuevo a cada ID antiguo y detecta referencias rotas.
type idMap struct {
	m     map[vo.ID]vo.ID
	v     *domain.Validator
	newID func() vo.ID
}

func (m *idMap) define(table string, old vo.ID) vo.ID {
	if old.IsZero() {
		m.v.Add(table, "contains a record without id")
		return vo.NilID
	}
	if _, dup := m.m[old]; dup {
		m.v.Add(table, "contains duplicated ids")
		return vo.NilID
	}
	id := m.newID()
	m.m[old] = id
	return id
}

func (m *idMap) ref(field string, old vo.ID) vo.ID {
	id, ok := m.m[old]
	if !ok {
		m.v.Add(field, "references a record that is not in the backup")
		return vo.NilID
	}
	return id
}

func (m *idMap) refPtr(field string, old *vo.ID) *vo.ID {
	if old == nil {
		return nil
	}
	id := m.ref(field, *old)
	return &id
}

// Remap devuelve una copia de la instantánea lista para insertarse en la
// colección group: todos los registros reciben UUID nuevos, las referencias
// internas se reescriben, las rutas de blobs vuelven a ser absolutas y las
// plantillas de etiquetas pasan a ser de owner (los usuarios del origen no
// existen en el destino).
//
// Devuelve un error de validación si falta alguna referencia, si hay IDs
// duplicados, rutas de blob no válidas, ciclos, etiquetas a más de 5 niveles
// o cualquier registro que no cumpla sus invariantes.
func (s *Snapshot) Remap(group vo.TenantID, owner vo.ID, newID func() vo.ID) (Snapshot, error) {
	var v domain.Validator
	if group.IsZero() || owner.IsZero() {
		return Snapshot{}, domain.NewValidation("group", "is required")
	}
	if err := s.checkLimits(); err != nil {
		return Snapshot{}, err
	}
	ids := &idMap{m: make(map[vo.ID]vo.ID), v: &v, newID: newID}
	out := Snapshot{}

	// 1) Definir todos los IDs antes de resolver referencias (hay ciclos
	// entre tablas: entity_types -> templates -> entities -> entity_types).
	for _, t := range s.EntityTypes {
		ids.define("entity_types", t.ID)
	}
	for _, t := range s.Tags {
		ids.define("tags", t.ID)
	}
	for _, e := range s.Entities {
		ids.define("entities", e.ID)
		for _, f := range e.Fields {
			ids.define("entity_fields", f.ID)
		}
	}
	for _, t := range s.Templates {
		ids.define("entity_templates", t.ID)
		for _, f := range t.Fields {
			ids.define("template_fields", f.ID)
		}
	}
	for _, a := range s.Attachments {
		ids.define("attachments", a.ID)
	}
	for _, m := range s.Maintenance {
		ids.define("maintenance_entries", m.ID)
	}
	for _, l := range s.LabelTemplates {
		ids.define("label_templates", l.ID)
	}
	if err := v.Err(); err != nil {
		return Snapshot{}, err
	}

	// 2) Copiar con referencias reescritas.
	for _, t := range s.EntityTypes {
		t.ID, t.GroupID = ids.m[t.ID], group
		t.DefaultTemplateID = ids.refPtr("entity_types.defaultTemplateId", t.DefaultTemplateID)
		out.EntityTypes = append(out.EntityTypes, t)
	}
	for _, t := range s.Tags {
		t.ID, t.GroupID = ids.m[t.ID], group
		t.ParentID = ids.refPtr("tags.parentId", t.ParentID)
		out.Tags = append(out.Tags, t)
	}
	for _, e := range s.Entities {
		e.ID, e.GroupID = ids.m[e.ID], group
		e.TypeID = ids.ref("entities.entityTypeId", e.TypeID)
		e.ParentID = ids.refPtr("entities.parentId", e.ParentID)
		e.LocationID = ids.refPtr("entities.locationId", e.LocationID)
		e.Fields = remapFields(e.Fields, ids)
		out.Entities = append(out.Entities, e)
	}
	for _, l := range s.TagLinks {
		out.TagLinks = append(out.TagLinks, TagLink{
			EntityID: ids.ref("tag_entities.entityId", l.EntityID), TagID: ids.ref("tag_entities.tagId", l.TagID),
		})
	}
	for _, t := range s.Templates {
		t.ID, t.GroupID = ids.m[t.ID], group
		t.DefaultLocationID = ids.refPtr("entity_templates.locationId", t.DefaultLocationID)
		tags := make([]vo.ID, len(t.DefaultTagIDs))
		for i, id := range t.DefaultTagIDs {
			tags[i] = ids.ref("entity_templates.defaultTagIds", id)
		}
		t.DefaultTagIDs = tags
		t.Fields = remapFields(t.Fields, ids)
		out.Templates = append(out.Templates, t)
	}
	for _, a := range s.Attachments {
		a.ID = ids.m[a.ID]
		a.EntityID = ids.refPtr("attachments.entityId", a.EntityID)
		a.ThumbnailID = ids.refPtr("attachments.thumbnailId", a.ThumbnailID)
		if a.MimeType != media.ExternalLinkMime {
			if !ValidBlobKey(a.Path) {
				v.Add("attachments.path", "must be a content-addressed blob path")
			}
			a.Path = group.String() + "/" + a.Path
		}
		out.Attachments = append(out.Attachments, a)
	}
	for _, m := range s.Maintenance {
		m.ID = ids.m[m.ID]
		m.EntityID = ids.ref("maintenance_entries.entityId", m.EntityID)
		out.Maintenance = append(out.Maintenance, m)
	}
	for _, l := range s.LabelTemplates {
		l.ID, l.GroupID, l.OwnerID = ids.m[l.ID], group, owner
		out.LabelTemplates = append(out.LabelTemplates, l)
	}
	if err := v.Err(); err != nil {
		return Snapshot{}, err
	}
	if err := out.validate(); err != nil {
		return Snapshot{}, err
	}
	return out, nil
}

func remapFields(fs []entity.Field, ids *idMap) []entity.Field {
	out := make([]entity.Field, len(fs))
	for i, f := range fs {
		f.ID = ids.m[f.ID]
		out[i] = f
	}
	return out
}

func (s *Snapshot) checkLimits() error {
	total := 0
	for _, n := range s.Counts() {
		total += n
	}
	var v domain.Validator
	v.Check(len(s.Entities) <= MaxSnapshotEntities, "entities", "too many records")
	v.Check(len(s.Attachments) <= MaxSnapshotAttachments, "attachments", "too many records")
	v.Check(total <= MaxSnapshotRecords, "backup", "too many records")
	return v.Err()
}

// validate comprueba las invariantes de cada registro y las de jerarquía
// (sin ciclos de padres, override de ubicación, etiquetas a 5 niveles como
// máximo, miniaturas 1:1).
func (s *Snapshot) validate() error {
	var v domain.Validator
	for i := range s.EntityTypes {
		v.Merge(fmt.Sprintf("entity_types[%d].", i), s.EntityTypes[i].Validate())
	}
	for i := range s.Tags {
		v.Merge(fmt.Sprintf("tags[%d].", i), s.Tags[i].Validate())
	}
	isLocation := make(map[vo.ID]bool, len(s.EntityTypes))
	for _, t := range s.EntityTypes {
		isLocation[t.ID] = t.IsLocation
	}
	nodes := make(map[vo.ID]entity.Node, len(s.Entities))
	for i := range s.Entities {
		e := &s.Entities[i]
		v.Merge(fmt.Sprintf("entities[%d].", i), e.Validate())
		nodes[e.ID] = entity.Node{ID: e.ID, ParentID: e.ParentID, LocationID: e.LocationID, IsLocation: isLocation[e.TypeID]}
	}
	for i := range s.Templates {
		v.Merge(fmt.Sprintf("entity_templates[%d].", i), s.Templates[i].Validate())
	}
	for i := range s.Maintenance {
		v.Merge(fmt.Sprintf("maintenance_entries[%d].", i), s.Maintenance[i].Validate())
	}
	for i := range s.LabelTemplates {
		v.Merge(fmt.Sprintf("label_templates[%d].", i), s.LabelTemplates[i].Validate())
	}
	if err := v.Err(); err != nil {
		return err
	}
	if err := checkEntityHierarchy(nodes); err != nil {
		return err
	}
	if err := checkTagHierarchy(s.Tags); err != nil {
		return err
	}
	return s.checkAttachments()
}

func checkEntityHierarchy(nodes map[vo.ID]entity.Node) error {
	for id, n := range nodes {
		var parent, loc *entity.Node
		if n.ParentID != nil {
			p := nodes[*n.ParentID]
			parent = &p
		}
		if n.LocationID != nil {
			l := nodes[*n.LocationID]
			loc = &l
		}
		if err := entity.CheckPlacement(id, parent, loc); err != nil {
			return err
		}
		// Sin ciclos: subir por los padres no puede volver a id.
		seen := map[vo.ID]bool{id: true}
		for cur := n.ParentID; cur != nil; cur = nodes[*cur].ParentID {
			if seen[*cur] {
				return domain.NewValidation("entities.parentId", "would create a cycle in the hierarchy")
			}
			seen[*cur] = true
		}
	}
	return nil
}

func checkTagHierarchy(tags []taxonomy.Tag) error {
	parentOf := make(map[vo.ID]vo.ID, len(tags))
	for _, t := range tags {
		if t.ParentID != nil {
			parentOf[t.ID] = *t.ParentID
		}
	}
	for _, t := range tags {
		// Ancestors se detiene ante un ciclo: si la raíz alcanzada aún tiene
		// padre, la cadena vuelve sobre sí misma.
		anc := taxonomy.Ancestors(t.ID, parentOf)
		root := t.ID
		if len(anc) > 0 {
			root = anc[len(anc)-1]
		}
		if _, hasParent := parentOf[root]; hasParent {
			return domain.NewValidation("tags.parentId", "would create a cycle")
		}
		if len(anc)+1 > taxonomy.MaxTagDepth {
			return domain.NewValidation("tags.parentId", "tag hierarchy cannot be deeper than 5 levels")
		}
	}
	return nil
}

func (s *Snapshot) checkAttachments() error {
	var v domain.Validator
	byID := make(map[vo.ID]*media.Attachment, len(s.Attachments))
	for i := range s.Attachments {
		byID[s.Attachments[i].ID] = &s.Attachments[i]
	}
	thumbOwner := map[vo.ID]vo.ID{}
	for i := range s.Attachments {
		a := &s.Attachments[i]
		v.Merge(fmt.Sprintf("attachments[%d].", i), a.Validate())
		if a.ThumbnailID == nil {
			continue
		}
		th := byID[*a.ThumbnailID]
		if th == nil || th.Type != media.TypeThumbnail {
			v.Add("attachments.thumbnailId", "must reference a thumbnail")
			continue
		}
		if prev, dup := thumbOwner[th.ID]; dup && prev != a.ID {
			v.Add("attachments.thumbnailId", "a thumbnail belongs to a single attachment")
		}
		thumbOwner[th.ID] = a.ID
	}
	return v.Err()
}
