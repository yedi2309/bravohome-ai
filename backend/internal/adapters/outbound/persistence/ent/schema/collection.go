package schema

import (
	"encoding/json"

	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// EntityTemplate guarda valores por defecto para crear artículos.
type EntityTemplate struct{ ent.Schema }

// Annotations de EntityTemplate.
func (EntityTemplate) Annotations() []schema.Annotation {
	return []schema.Annotation{table("entity_templates")}
}

// Mixin de EntityTemplate.
func (EntityTemplate) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}, DetailsMixin{}, GroupMixin{ref: "entity_templates"}}
}

// Fields de EntityTemplate.
func (EntityTemplate) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("location_id", uuid.UUID{}).Optional().Nillable(),
		field.Text("notes").MaxLen(10000).Default(""),
		field.Float("default_quantity").Default(1),
		field.Bool("default_insured").Default(false),
		field.String("default_name").MaxLen(255).Default(""),
		field.Text("default_description").MaxLen(1000).Default(""),
		field.String("default_manufacturer").MaxLen(255).Default(""),
		field.String("default_model_number").MaxLen(255).Default(""),
		field.Bool("default_lifetime_warranty").Default(false),
		field.Text("default_warranty_details").MaxLen(10000).Default(""),
		field.Bool("include_warranty_fields").Default(false),
		field.Bool("include_purchase_fields").Default(false),
		field.Bool("include_sold_fields").Default(false),
		field.JSON("default_tag_ids", []uuid.UUID{}).Optional(),
	}
}

// Edges de EntityTemplate.
func (EntityTemplate) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("location", Entity.Type).Ref("templates_located").Field("location_id").Unique(),
		edge.To("fields", TemplateField.Type).Annotations(cascade()),
		edge.From("entity_types", EntityType.Type).Ref("default_template"),
	}
}

// Indexes de EntityTemplate.
func (EntityTemplate) Indexes() []ent.Index { return []ent.Index{index.Fields("name")} }

// TemplateField es un campo personalizado de una plantilla.
type TemplateField struct{ ent.Schema }

// Annotations de TemplateField.
func (TemplateField) Annotations() []schema.Annotation {
	return []schema.Annotation{table("template_fields")}
}

// Mixin de TemplateField.
func (TemplateField) Mixin() []ent.Mixin { return []ent.Mixin{BaseMixin{}, DetailsMixin{}} }

// Fields de TemplateField.
func (TemplateField) Fields() []ent.Field {
	return append(customFieldColumns(), field.UUID("entity_template_id", uuid.UUID{}))
}

// Edges de TemplateField.
func (TemplateField) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("entity_template", EntityTemplate.Type).Ref("fields").Field("entity_template_id").Unique().Required(),
	}
}

// Indexes de TemplateField.
func (TemplateField) Indexes() []ent.Index { return []ent.Index{index.Fields("entity_template_id")} }

// Attachment es un fichero o enlace de una entidad. Una miniatura es un
// Attachment de tipo thumbnail sin entity_id, enlazado 1:1 desde el original.
type Attachment struct{ ent.Schema }

// Annotations de Attachment.
func (Attachment) Annotations() []schema.Annotation {
	return []schema.Annotation{table("attachments")}
}

// Mixin de Attachment.
func (Attachment) Mixin() []ent.Mixin { return []ent.Mixin{BaseMixin{}} }

// Fields de Attachment.
func (Attachment) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("entity_id", uuid.UUID{}).Optional().Nillable(),
		field.UUID("thumbnail_id", uuid.UUID{}).Optional().Nillable(),
		field.Enum("type").Values("photo", "manual", "warranty", "attachment", "receipt", "thumbnail").Default("attachment"),
		field.Bool("primary").Default(false),
		field.String("title").MaxLen(255).Default(""),
		field.String("path").MaxLen(1024),
		field.String("mime_type").MaxLen(255).Default("application/octet-stream"),
	}
}

// Edges de Attachment.
func (Attachment) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("entity", Entity.Type).Ref("attachments").Field("entity_id").Unique(),
		edge.To("original", Attachment.Type).Unique().Annotations(setNull()).
			From("thumbnail").Field("thumbnail_id").Unique(),
	}
}

// Indexes de Attachment.
func (Attachment) Indexes() []ent.Index {
	return []ent.Index{index.Fields("entity_id"), index.Fields("path")}
}

// MaintenanceEntry es una tarea de mantenimiento de una entidad.
type MaintenanceEntry struct{ ent.Schema }

// Annotations de MaintenanceEntry.
func (MaintenanceEntry) Annotations() []schema.Annotation {
	return []schema.Annotation{table("maintenance_entries")}
}

// Mixin de MaintenanceEntry.
func (MaintenanceEntry) Mixin() []ent.Mixin { return []ent.Mixin{BaseMixin{}} }

// Fields de MaintenanceEntry.
func (MaintenanceEntry) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("entity_id", uuid.UUID{}),
		field.Time("date").Optional().Nillable(),
		field.Time("scheduled_date").Optional().Nillable(),
		field.String("name").MaxLen(255).NotEmpty(),
		field.String("description").MaxLen(1000).Default(""),
		field.Float("cost").Default(0),
	}
}

// Edges de MaintenanceEntry.
func (MaintenanceEntry) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("entity", Entity.Type).Ref("maintenance_entries").Field("entity_id").Unique().Required(),
	}
}

// Indexes de MaintenanceEntry.
func (MaintenanceEntry) Indexes() []ent.Index {
	return []ent.Index{index.Fields("entity_id"), index.Fields("scheduled_date", "date")}
}

// Notifier es un canal Shoutrrr de un usuario en una colección.
type Notifier struct{ ent.Schema }

// Annotations de Notifier.
func (Notifier) Annotations() []schema.Annotation { return []schema.Annotation{table("notifiers")} }

// Mixin de Notifier.
func (Notifier) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}, GroupMixin{ref: "notifiers"}, UserMixin{ref: "notifiers"}}
}

// Fields de Notifier.
func (Notifier) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").MaxLen(255).NotEmpty(),
		field.String("url").MaxLen(2083).Sensitive(),
		field.Bool("is_active").Default(true),
	}
}

// Indexes de Notifier (sección 3.2).
func (Notifier) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "is_active"),
		index.Fields("group_id", "is_active"),
	}
}

// Export es un trabajo de exportación o importación.
type Export struct{ ent.Schema }

// Annotations de Export.
func (Export) Annotations() []schema.Annotation { return []schema.Annotation{table("exports")} }

// Mixin de Export.
func (Export) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}, GroupMixin{ref: "exports"}}
}

// Fields de Export.
func (Export) Fields() []ent.Field {
	return []ent.Field{
		field.Enum("kind").Values("export", "import"),
		field.Enum("status").Values("pending", "running", "completed", "failed").Default("pending"),
		field.Int("progress").Default(0),
		field.String("artifact_path").MaxLen(1024).Default(""),
		field.Int64("size_bytes").Default(0),
		field.String("error").MaxLen(1000).Default(""),
	}
}

// Indexes de Export (sección 3.2).
func (Export) Indexes() []ent.Index { return []ent.Index{index.Fields("group_id", "status")} }

// LabelTemplate es un diseño de etiqueta Fabric.js.
type LabelTemplate struct{ ent.Schema }

// Annotations de LabelTemplate.
func (LabelTemplate) Annotations() []schema.Annotation {
	return []schema.Annotation{table("label_templates")}
}

// Mixin de LabelTemplate.
func (LabelTemplate) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}, DetailsMixin{}, GroupMixin{ref: "label_templates"}}
}

// Fields de LabelTemplate.
func (LabelTemplate) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("owner_id", uuid.UUID{}),
		field.Float("width"),
		field.Float("height"),
		field.String("preset").MaxLen(255).Default(""),
		field.Bool("is_shared").Default(false),
		field.JSON("canvas_data", json.RawMessage{}).Optional(),
		field.String("output_format").MaxLen(8).Default("png"),
		field.Int("dpi").Default(300),
		field.JSON("sheet_layout", json.RawMessage{}).Optional(),
		field.Float("offset_x").Default(0),
		field.Float("offset_y").Default(0),
	}
}

// Edges de LabelTemplate.
func (LabelTemplate) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("owner", User.Type).Ref("label_templates").Field("owner_id").Unique().Required(),
	}
}

// Indexes de LabelTemplate (sección 3.2).
func (LabelTemplate) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("name"),
		index.Fields("is_shared"),
		index.Fields("preset"),
		index.Fields("owner_id"),
	}
}
