package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// EntityType clasifica entidades; is_location distingue ubicaciones.
type EntityType struct{ ent.Schema }

// Annotations de EntityType.
func (EntityType) Annotations() []schema.Annotation {
	return []schema.Annotation{table("entity_types")}
}

// Mixin de EntityType.
func (EntityType) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}, DetailsMixin{}, GroupMixin{ref: "entity_types"}}
}

// Fields de EntityType.
func (EntityType) Fields() []ent.Field {
	return []ent.Field{
		field.Bool("is_location").Default(false),
		field.String("icon").MaxLen(128).Default(""),
		field.UUID("default_template_id", uuid.UUID{}).Optional().Nillable(),
	}
}

// Edges de EntityType. Un tipo con entidades no se puede borrar: NO ACTION
// lo impide igual que RESTRICT pero comprueba al final de la sentencia, de
// modo que borrar la colección (cascada a tipos y entidades) sí funciona.
func (EntityType) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("entities", Entity.Type).Annotations(noAction()),
		edge.To("default_template", EntityTemplate.Type).Unique().Field("default_template_id").Annotations(setNull()),
	}
}

// Entity es un artículo o una ubicación (modelo unificado, ADR-003).
type Entity struct{ ent.Schema }

// Annotations de Entity.
func (Entity) Annotations() []schema.Annotation { return []schema.Annotation{table("entities")} }

// Mixin de Entity.
func (Entity) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}, DetailsMixin{}, GroupMixin{ref: "entities"}}
}

// Fields de Entity.
func (Entity) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("entity_type_id", uuid.UUID{}),
		field.UUID("parent_id", uuid.UUID{}).Optional().Nillable(),
		field.UUID("location_id", uuid.UUID{}).Optional().Nillable(),
		field.String("icon").MaxLen(128).Default(""),
		field.String("import_ref").MaxLen(255).Default(""),
		field.Text("notes").MaxLen(10000).Default(""),
		field.Float("quantity").Default(1),
		field.Bool("insured").Default(false),
		field.Bool("archived").Default(false),
		field.Int64("asset_id").Default(0),
		field.Bool("sync_child_entity_locations").Default(false),
		field.String("serial_number").MaxLen(255).Default(""),
		field.String("model_number").MaxLen(255).Default(""),
		field.String("manufacturer").MaxLen(255).Default(""),
		field.Bool("lifetime_warranty").Default(false),
		field.Time("warranty_expires").Optional().Nillable(),
		field.Text("warranty_details").MaxLen(10000).Default(""),
		field.Time("purchase_date").Optional().Nillable(),
		field.String("purchase_from").MaxLen(255).Default(""),
		field.Float("purchase_price").Default(0),
		field.Time("sold_date").Optional().Nillable(),
		field.String("sold_to").MaxLen(255).Default(""),
		field.Float("sold_price").Default(0),
		field.Text("sold_notes").MaxLen(10000).Default(""),
	}
}

// Edges de Entity.
func (Entity) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("entity_type", EntityType.Type).Ref("entities").Field("entity_type_id").Unique().Required(),
		edge.To("children", Entity.Type).Annotations(setNull()).
			From("parent").Field("parent_id").Unique(),
		edge.To("located_entities", Entity.Type).Annotations(setNull()).
			From("location").Field("location_id").Unique(),
		edge.To("fields", EntityField.Type).Annotations(cascade()),
		edge.To("attachments", Attachment.Type).Annotations(cascade()),
		edge.To("maintenance_entries", MaintenanceEntry.Type).Annotations(cascade()),
		edge.From("tags", Tag.Type).Ref("entities"),
		edge.To("templates_located", EntityTemplate.Type).Annotations(setNull()),
	}
}

// Indexes de Entity (sección 3.2 de la especificación).
func (Entity) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("name"),
		index.Fields("manufacturer"),
		index.Fields("model_number"),
		index.Fields("serial_number"),
		index.Fields("archived"),
		index.Fields("asset_id"),
		index.Fields("group_id", "asset_id"),
		index.Fields("parent_id"),
		index.Fields("location_id"),
		index.Fields("entity_type_id"),
	}
}

// EntityField es un campo personalizado de una entidad.
type EntityField struct{ ent.Schema }

// Annotations de EntityField.
func (EntityField) Annotations() []schema.Annotation {
	return []schema.Annotation{table("entity_fields")}
}

// Mixin de EntityField.
func (EntityField) Mixin() []ent.Mixin { return []ent.Mixin{BaseMixin{}, DetailsMixin{}} }

// Fields de EntityField.
func (EntityField) Fields() []ent.Field {
	return append(customFieldColumns(), field.UUID("entity_id", uuid.UUID{}))
}

// Edges de EntityField.
func (EntityField) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("entity", Entity.Type).Ref("fields").Field("entity_id").Unique().Required(),
	}
}

// Indexes de EntityField.
func (EntityField) Indexes() []ent.Index {
	return []ent.Index{index.Fields("entity_id"), index.Fields("name")}
}

// customFieldColumns son las columnas comunes de campos personalizados.
func customFieldColumns() []ent.Field {
	return []ent.Field{
		field.Enum("type").Values("text", "number", "boolean", "time"),
		field.Text("text_value").MaxLen(10000).Default(""),
		field.Int("number_value").Default(0),
		field.Bool("boolean_value").Default(false),
		field.Time("time_value").Optional().Nillable(),
	}
}

// Tag es una etiqueta jerárquica (profundidad máxima 5, validada en dominio).
type Tag struct{ ent.Schema }

// Annotations de Tag.
func (Tag) Annotations() []schema.Annotation { return []schema.Annotation{table("tags")} }

// Mixin de Tag.
func (Tag) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}, DetailsMixin{}, GroupMixin{ref: "tags"}}
}

// Fields de Tag.
func (Tag) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("parent_id", uuid.UUID{}).Optional().Nillable(),
		field.String("color").MaxLen(255).Default(""),
		field.String("icon").MaxLen(128).Default(""),
	}
}

// Edges de Tag. La relación con entidades es M:N en la tabla tag_entities.
func (Tag) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("children", Tag.Type).Annotations(setNull()).
			From("parent").Field("parent_id").Unique(),
		edge.To("entities", Entity.Type),
	}
}

// Indexes de Tag.
func (Tag) Indexes() []ent.Index { return []ent.Index{index.Fields("parent_id")} }
