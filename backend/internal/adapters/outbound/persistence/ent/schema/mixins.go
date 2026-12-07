// Package schema define los 19 esquemas Ent de BravoHome. Toda modificación
// exige una migración Goose equivalente para sqlite3 y postgres (ADR-004).
package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"entgo.io/ent/schema/mixin"
	"github.com/google/uuid"
)

// BaseMixin aporta id UUID, created_at inmutable y updated_at.
type BaseMixin struct {
	mixin.Schema
}

// Fields de BaseMixin.
func (BaseMixin) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New).Immutable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// DetailsMixin aporta name (1..255) y description (<=1000).
type DetailsMixin struct {
	mixin.Schema
}

// Fields de DetailsMixin.
func (DetailsMixin) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").MaxLen(255).NotEmpty(),
		field.String("description").MaxLen(1000).Optional(),
	}
}

// GroupMixin aporta la columna group_id y el edge obligatorio a Group. ref es
// el nombre del edge inverso en Group. Al borrar el grupo se borran sus filas.
type GroupMixin struct {
	mixin.Schema
	ref string
}

// Fields de GroupMixin.
func (GroupMixin) Fields() []ent.Field {
	return []ent.Field{field.UUID("group_id", uuid.UUID{})}
}

// Edges de GroupMixin.
func (m GroupMixin) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("group", Group.Type).Ref(m.ref).Field("group_id").Unique().Required(),
	}
}

// Indexes de GroupMixin: todas las consultas filtran por group_id.
func (GroupMixin) Indexes() []ent.Index {
	return []ent.Index{index.Fields("group_id")}
}

// UserMixin aporta la columna user_id y el edge obligatorio a User.
type UserMixin struct {
	mixin.Schema
	ref string
}

// Fields de UserMixin.
func (UserMixin) Fields() []ent.Field {
	return []ent.Field{field.UUID("user_id", uuid.UUID{})}
}

// Edges de UserMixin.
func (m UserMixin) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).Ref(m.ref).Field("user_id").Unique().Required(),
	}
}

// Indexes de UserMixin.
func (UserMixin) Indexes() []ent.Index {
	return []ent.Index{index.Fields("user_id")}
}

// cascade es la anotación de borrado en cascada para edges O2M.
func cascade() *entsql.Annotation { return entsql.OnDelete(entsql.Cascade) }

// setNull es la anotación ON DELETE SET NULL.
func setNull() *entsql.Annotation { return entsql.OnDelete(entsql.SetNull) }

// noAction es la anotación ON DELETE NO ACTION (comprobación diferida al
// final de la sentencia).
func noAction() *entsql.Annotation { return entsql.OnDelete(entsql.NoAction) }

// table fija el nombre de la tabla.
func table(name string) entsql.Annotation { return entsql.Annotation{Table: name} }
