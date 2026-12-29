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

// User es una cuenta.
type User struct{ ent.Schema }

// Annotations de User.
func (User) Annotations() []schema.Annotation { return []schema.Annotation{table("users")} }

// Mixin de User.
func (User) Mixin() []ent.Mixin { return []ent.Mixin{BaseMixin{}} }

// Fields de User.
func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").MaxLen(255).NotEmpty(),
		field.String("email").MaxLen(255).NotEmpty().Unique(),
		field.String("password").Optional().Sensitive(),
		field.Bool("is_superuser").Default(false),
		field.Time("activated_on").Optional().Nillable(),
		field.String("oidc_issuer").Optional().Nillable(),
		field.String("oidc_subject").Optional().Nillable(),
		field.UUID("default_group_id", uuid.UUID{}).Optional().Nillable(),
		field.JSON("settings", json.RawMessage{}).Optional(),
		// Claves de IA externas del usuario, cifradas con AES-256-GCM (ADR-021).
		field.Bytes("ai_credentials").Optional().Nillable().Sensitive(),
	}
}

// Edges de User.
func (User) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("groups", Group.Type).Through("memberships", UserGroup.Type),
		edge.To("auth_tokens", AuthTokens.Type).Annotations(cascade()),
		edge.To("api_keys", APIKey.Type).Annotations(cascade()),
		edge.To("password_reset_tokens", PasswordResetTokens.Type).Annotations(cascade()),
		edge.To("notifiers", Notifier.Type).Annotations(cascade()),
		edge.To("label_templates", LabelTemplate.Type).Annotations(cascade()),
	}
}

// Indexes de User.
func (User) Indexes() []ent.Index {
	return []ent.Index{index.Fields("oidc_issuer", "oidc_subject").Unique()}
}

// Group es una colección (tenant).
type Group struct{ ent.Schema }

// Annotations de Group.
func (Group) Annotations() []schema.Annotation { return []schema.Annotation{table("groups")} }

// Mixin de Group.
func (Group) Mixin() []ent.Mixin { return []ent.Mixin{BaseMixin{}} }

// Fields de Group.
func (Group) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").MaxLen(255).NotEmpty(),
		field.String("currency").MaxLen(3).Default("USD"),
	}
}

// Edges de Group. Borrar una colección borra todo su contenido.
func (Group) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("users", User.Type).Ref("groups").Through("memberships", UserGroup.Type),
		edge.To("invitation_tokens", GroupInvitationToken.Type).Annotations(cascade()),
		edge.To("entity_types", EntityType.Type).Annotations(cascade()),
		edge.To("entities", Entity.Type).Annotations(cascade()),
		edge.To("tags", Tag.Type).Annotations(cascade()),
		edge.To("entity_templates", EntityTemplate.Type).Annotations(cascade()),
		edge.To("notifiers", Notifier.Type).Annotations(cascade()),
		edge.To("exports", Export.Type).Annotations(cascade()),
		edge.To("label_templates", LabelTemplate.Type).Annotations(cascade()),
	}
}

// UserGroup es la pertenencia de un usuario a una colección con su rol.
type UserGroup struct{ ent.Schema }

// Annotations de UserGroup: clave primaria compuesta.
func (UserGroup) Annotations() []schema.Annotation {
	return []schema.Annotation{table("user_groups"), field.ID("user_id", "group_id")}
}

// Fields de UserGroup.
func (UserGroup) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("user_id", uuid.UUID{}),
		field.UUID("group_id", uuid.UUID{}),
		field.Enum("role").Values("user", "owner").Default("user"),
	}
}

// Edges de UserGroup.
func (UserGroup) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("user", User.Type).Unique().Required().Field("user_id").Annotations(cascade()),
		edge.To("group", Group.Type).Unique().Required().Field("group_id").Annotations(cascade()),
	}
}

// GroupInvitationToken es una invitación a una colección.
type GroupInvitationToken struct{ ent.Schema }

// Annotations de GroupInvitationToken.
func (GroupInvitationToken) Annotations() []schema.Annotation {
	return []schema.Annotation{table("group_invitation_tokens")}
}

// Mixin de GroupInvitationToken.
func (GroupInvitationToken) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}, GroupMixin{ref: "invitation_tokens"}}
}

// Fields de GroupInvitationToken.
func (GroupInvitationToken) Fields() []ent.Field {
	return []ent.Field{
		field.Bytes("token").Unique().Sensitive(),
		field.Time("expires_at"),
		field.Int("uses").Default(0),
	}
}

// AuthTokens es un token de sesión (se guarda su SHA-256).
type AuthTokens struct{ ent.Schema }

// Annotations de AuthTokens.
func (AuthTokens) Annotations() []schema.Annotation {
	return []schema.Annotation{table("auth_tokens")}
}

// Mixin de AuthTokens.
func (AuthTokens) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}, UserMixin{ref: "auth_tokens"}}
}

// Fields de AuthTokens.
func (AuthTokens) Fields() []ent.Field {
	return []ent.Field{
		field.Bytes("token").Unique().Sensitive(),
		field.Time("expires_at"),
	}
}

// Edges de AuthTokens.
func (AuthTokens) Edges() []ent.Edge {
	return []ent.Edge{edge.To("roles", AuthRoles.Type).Unique().Annotations(cascade())}
}

// Indexes de AuthTokens.
func (AuthTokens) Indexes() []ent.Index { return []ent.Index{index.Fields("expires_at")} }

// AuthRoles es el rol de un token de sesión.
type AuthRoles struct{ ent.Schema }

// Annotations de AuthRoles.
func (AuthRoles) Annotations() []schema.Annotation {
	return []schema.Annotation{table("auth_roles")}
}

// Fields de AuthRoles.
func (AuthRoles) Fields() []ent.Field {
	return []ent.Field{
		field.Enum("role").Values("admin", "user", "attachments").Default("user"),
		field.UUID("token_id", uuid.UUID{}),
	}
}

// Edges de AuthRoles.
func (AuthRoles) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("token", AuthTokens.Type).Ref("roles").Unique().Required().Field("token_id"),
	}
}

// APIKey es una clave estática bh_ (se guarda su HMAC-SHA256).
type APIKey struct{ ent.Schema }

// Annotations de APIKey.
func (APIKey) Annotations() []schema.Annotation { return []schema.Annotation{table("api_keys")} }

// Mixin de APIKey.
func (APIKey) Mixin() []ent.Mixin { return []ent.Mixin{BaseMixin{}, UserMixin{ref: "api_keys"}} }

// Fields de APIKey.
func (APIKey) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").MaxLen(255).NotEmpty(),
		field.Bytes("token").Unique().Sensitive(),
		field.Time("expires_at").Optional().Nillable(),
		field.Time("last_used_at").Optional().Nillable(),
	}
}

// PasswordResetTokens es un token de restablecimiento (se guarda su SHA-256).
type PasswordResetTokens struct{ ent.Schema }

// Annotations de PasswordResetTokens.
func (PasswordResetTokens) Annotations() []schema.Annotation {
	return []schema.Annotation{table("password_reset_tokens")}
}

// Mixin de PasswordResetTokens.
func (PasswordResetTokens) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}, UserMixin{ref: "password_reset_tokens"}}
}

// Fields de PasswordResetTokens.
func (PasswordResetTokens) Fields() []ent.Field {
	return []ent.Field{
		field.Bytes("token").Unique().Sensitive(),
		field.Time("expires_at"),
		field.Time("used_at").Optional().Nillable(),
	}
}
