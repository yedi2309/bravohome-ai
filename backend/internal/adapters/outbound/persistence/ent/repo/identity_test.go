package repo_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func TestUsers(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)

		byEmail, err := e.r.Users.FindByEmail(ctx, f.owner.Email)
		if err != nil || byEmail.ID != f.owner.ID || byEmail.PasswordHash != "$argon2id$test" {
			t.Fatalf("FindByEmail: %+v %v", byEmail, err)
		}
		_, err = e.r.Users.Create(ctx, identity.User{Name: "Dup", Email: f.owner.Email, PasswordHash: "x"})
		wantErr(t, err, domain.ErrConflict)

		u := byEmail
		u.Name = "Renombrado"
		u.OIDCIssuer, u.OIDCSubject = "https://idp.example", "sub-123"
		now := time.Now().UTC().Truncate(time.Second)
		u.ActivatedOn = &now
		if _, err := e.r.Users.Update(ctx, u); err != nil {
			t.Fatal(err)
		}
		oidc, err := e.r.Users.FindByOIDC(ctx, "https://idp.example", "sub-123")
		if err != nil || oidc.Name != "Renombrado" || oidc.ActivatedOn == nil {
			t.Fatalf("FindByOIDC: %+v %v", oidc, err)
		}
		other := newFixture(t, e).owner
		other.OIDCIssuer, other.OIDCSubject = "https://idp.example", "sub-123"
		_, err = e.r.Users.Update(ctx, other)
		wantErr(t, err, domain.ErrConflict)

		settings := []byte(`{"theme":"glassdark"}`)
		if err := e.r.Users.UpdateSettings(ctx, u.ID, settings); err != nil {
			t.Fatal(err)
		}
		if err := e.r.Users.UpdateSettings(ctx, u.ID, make([]byte, identity.MaxSettingsBytes+1)); !isValidation(err) {
			t.Fatal("settings > 64 KiB")
		}
		if err := e.r.Users.UpdatePassword(ctx, u.ID, "$argon2id$new"); err != nil {
			t.Fatal(err)
		}
		got, _ := e.r.Users.FindByID(ctx, u.ID)
		// PostgreSQL guarda jsonb y normaliza el formato: se compara el contenido.
		var stored map[string]any
		if err := json.Unmarshal(got.Settings, &stored); err != nil || stored["theme"] != "glassdark" || got.PasswordHash != "$argon2id$new" {
			t.Fatalf("settings=%s hash=%s", got.Settings, got.PasswordHash)
		}
		n, _ := e.r.Users.Count(ctx)
		if n != 2 {
			t.Fatalf("usuarios = %d", n)
		}
		if err := e.r.Users.Delete(ctx, other.ID); err != nil {
			t.Fatal(err)
		}
		_, err = e.r.Users.FindByID(ctx, other.ID)
		wantErr(t, err, domain.ErrNotFound)
	})
}

func TestSessionsAndResetTokens(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f := newFixture(t, e)
		now := time.Now().UTC()
		mk := func(hash string, role vo.AuthRole, exp time.Time) identity.AuthToken {
			tok := identity.AuthToken{ID: vo.NewID(), UserID: f.owner.ID, TokenHash: []byte(hash), Role: role, ExpiresAt: exp}
			if err := e.r.Tokens.CreateSession(ctx, tok); err != nil {
				t.Fatal(err)
			}
			return tok
		}
		session := mk("h-user", vo.AuthRoleUser, now.Add(time.Hour))
		mk("h-att", vo.AuthRoleAttachments, now.Add(time.Hour))
		mk("h-old", vo.AuthRoleUser, now.Add(-time.Hour))

		got, err := e.r.Tokens.FindSessionByHash(ctx, []byte("h-att"))
		if err != nil || got.Role != vo.AuthRoleAttachments || got.UserID != f.owner.ID {
			t.Fatalf("FindSessionByHash: %+v %v", got, err)
		}
		if err := e.r.Tokens.CreateSession(ctx, identity.AuthToken{UserID: f.owner.ID, TokenHash: []byte("bad"), Role: "root"}); !isValidation(err) {
			t.Fatal("rol inválido")
		}
		purged, _ := e.r.Tokens.PurgeExpiredSessions(ctx, now)
		if purged != 1 {
			t.Fatalf("purgados = %d", purged)
		}
		if err := e.r.Tokens.DeleteSessionsExcept(ctx, f.owner.ID, []vo.ID{session.ID}); err != nil {
			t.Fatal(err)
		}
		_, err = e.r.Tokens.FindSessionByHash(ctx, []byte("h-att"))
		wantErr(t, err, domain.ErrNotFound)
		if _, err := e.r.Tokens.FindSessionByHash(ctx, []byte("h-user")); err != nil {
			t.Fatal("la sesión conservada debe seguir")
		}
		if err := e.r.Tokens.DeleteSession(ctx, []byte("h-user")); err != nil {
			t.Fatal(err)
		}
		byID := mk("h-id", vo.AuthRoleUser, now.Add(time.Hour))
		wantErr(t, e.r.Tokens.DeleteSessionByID(ctx, vo.NewID(), byID.ID), domain.ErrNotFound)
		if err := e.r.Tokens.DeleteSessionByID(ctx, f.owner.ID, byID.ID); err != nil {
			t.Fatal(err)
		}
		_, err = e.r.Tokens.FindSessionByHash(ctx, []byte("h-id"))
		wantErr(t, err, domain.ErrNotFound)
		mk("h-x", vo.AuthRoleUser, now.Add(time.Hour))
		_ = e.r.Tokens.DeleteAllSessions(ctx, f.owner.ID)
		_, err = e.r.Tokens.FindSessionByHash(ctx, []byte("h-x"))
		wantErr(t, err, domain.ErrNotFound)

		reset := identity.PasswordResetToken{ID: vo.NewID(), UserID: f.owner.ID, TokenHash: []byte("r1"), ExpiresAt: now.Add(time.Hour)}
		if err := e.r.Tokens.CreateReset(ctx, reset); err != nil {
			t.Fatal(err)
		}
		found, err := e.r.Tokens.FindResetByHash(ctx, []byte("r1"))
		if err != nil || found.UsedAt != nil {
			t.Fatal(err)
		}
		first := e.r.Tokens.MarkResetUsed(ctx, reset.ID, now)
		second := e.r.Tokens.MarkResetUsed(ctx, reset.ID, now)
		if first != nil {
			t.Fatal(first)
		}
		wantErr(t, second, domain.ErrNotFound)
		purged, _ = e.r.Tokens.PurgeExpiredResets(ctx, now)
		if purged != 1 {
			t.Fatalf("los tokens usados se purgan: %d", purged)
		}

		// Regresión: el scheduler pasa la hora local. En SQLite las fechas se
		// comparan como texto, así que una hora UTC+14 sin normalizar haría
		// caducar antes de tiempo un token que vence dentro de 1 h.
		east := time.FixedZone("UTC+14", 14*3600)
		live := identity.PasswordResetToken{ID: vo.NewID(), UserID: f.owner.ID, TokenHash: []byte("r2"), ExpiresAt: now.Add(time.Hour)}
		if err := e.r.Tokens.CreateReset(ctx, live); err != nil {
			t.Fatal(err)
		}
		mk("h-tz", vo.AuthRoleUser, now.Add(time.Hour))
		if n, _ := e.r.Tokens.PurgeExpiredResets(ctx, now.In(east)); n != 0 {
			t.Fatalf("un token vigente no se purga con hora local: %d", n)
		}
		if n, _ := e.r.Tokens.PurgeExpiredSessions(ctx, now.In(east)); n != 0 {
			t.Fatalf("una sesión vigente no se purga con hora local: %d", n)
		}
	})
}

func TestAPIKeys(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f, other := newFixture(t, e), newFixture(t, e)
		exp := time.Now().UTC().Add(24 * time.Hour)
		key := identity.APIKey{ID: vo.NewID(), UserID: f.owner.ID, Name: "CI", TokenHash: []byte("hmac-1"), ExpiresAt: &exp}
		if err := e.r.APIKeys.Create(ctx, key); err != nil {
			t.Fatal(err)
		}
		got, err := e.r.APIKeys.FindByHash(ctx, []byte("hmac-1"))
		if err != nil || got.Name != "CI" || got.ExpiresAt == nil {
			t.Fatal(err)
		}
		if err := e.r.APIKeys.TouchLastUsed(ctx, key.ID, time.Now()); err != nil {
			t.Fatal(err)
		}
		list, _ := e.r.APIKeys.ListByUser(ctx, f.owner.ID)
		if len(list) != 1 || list[0].LastUsedAt == nil {
			t.Fatal("ListByUser")
		}
		wantErr(t, e.r.APIKeys.Delete(ctx, other.owner.ID, key.ID), domain.ErrNotFound)
		if err := e.r.APIKeys.Delete(ctx, f.owner.ID, key.ID); err != nil {
			t.Fatal(err)
		}
	})
}

func TestMembershipAndInvitations(t *testing.T) {
	eachDialect(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		f, guest := newFixture(t, e), newFixture(t, e)
		now := time.Now().UTC()

		m, err := e.r.Groups.Membership(ctx, f.tenant, f.owner.ID)
		if err != nil || !m.IsOwner() {
			t.Fatal("el creador es propietario")
		}
		if err := e.r.Groups.AddMember(ctx, identity.Membership{UserID: guest.owner.ID, GroupID: f.tenant, Role: vo.RoleUser}); err != nil {
			t.Fatal(err)
		}
		wantErr(t, e.r.Groups.AddMember(ctx, identity.Membership{UserID: guest.owner.ID, GroupID: f.tenant, Role: vo.RoleUser}), domain.ErrConflict)
		members, _ := e.r.Groups.Members(ctx, f.tenant)
		owners, _ := e.r.Groups.CountOwners(ctx, f.tenant)
		groups, _ := e.r.Groups.ListForUser(ctx, guest.owner.ID)
		if len(members) != 2 || owners != 1 || len(groups) != 2 {
			t.Fatalf("miembros=%d propietarios=%d colecciones=%d", len(members), owners, len(groups))
		}
		g, _ := e.r.Groups.Get(ctx, f.tenant)
		g.Name, g.Currency = "Casa nueva", "USD"
		if updated, err := e.r.Groups.Update(ctx, f.tenant, g); err != nil || updated.Currency != "USD" {
			t.Fatal(err)
		}
		if err := e.r.Groups.RemoveMember(ctx, f.tenant, guest.owner.ID); err != nil {
			t.Fatal(err)
		}
		wantErr(t, e.r.Groups.RemoveMember(ctx, f.tenant, guest.owner.ID), domain.ErrNotFound)

		inv := identity.Invitation{ID: vo.NewID(), GroupID: f.tenant, TokenHash: []byte("inv"), ExpiresAt: now.Add(time.Hour), Uses: 2}
		if err := e.r.Invitations.Create(ctx, inv); err != nil {
			t.Fatal(err)
		}
		found, err := e.r.Invitations.FindByHash(ctx, []byte("inv"))
		if err != nil || found.GroupID != f.tenant {
			t.Fatal(err)
		}
		if err := found.Consume(now); err != nil {
			t.Fatal(err)
		}
		if err := e.r.Invitations.Save(ctx, found); err != nil {
			t.Fatal(err)
		}
		list, _ := e.r.Invitations.List(ctx, f.tenant)
		if len(list) != 1 || list[0].Uses != 1 {
			t.Fatalf("usos = %+v", list)
		}
		_ = e.r.Invitations.Create(ctx, identity.Invitation{ID: vo.NewID(), GroupID: f.tenant, TokenHash: []byte("old"), ExpiresAt: now.Add(-time.Hour), Uses: 1})
		purged, _ := e.r.Invitations.PurgeExpired(ctx, now)
		if purged != 1 {
			t.Fatalf("purgadas = %d", purged)
		}
		if err := e.r.Invitations.Delete(ctx, f.tenant, inv.ID); err != nil {
			t.Fatal(err)
		}
	})
}
