package identity_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

var now = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

func TestValidatePasswordNIST(t *testing.T) {
	cases := []struct {
		name, pw string
		ok       bool
	}{
		{"12 chars", "abcdefghijkl", true},
		{"passphrase with spaces", "correct horse battery staple", true},
		{"unicode counted as characters", "contraseña segura ñ", true},
		{"no composition rules needed", "alllowercaseletters", true},
		{"11 chars", "abcdefghijk", false},
		{"128 chars", strings.Repeat("ab", 64), true},
		{"129 chars", strings.Repeat("a", 128) + "b", false},
		{"only spaces", strings.Repeat(" ", 12), false},
		{"single repeated", strings.Repeat("a", 20), false},
		{"control char", "abcdefghijkl\x00", false},
		{"invalid utf8", "abcdefghijkl\xff", false},
		{"equals email", "ana@example.com", false},
		{"equals local part", "anagarcia.longname", false},
		{"equals name without spaces", "AnaGarciaLopez", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := identity.ValidatePassword(c.pw, "ana@example.com", "Ana Garcia Lopez")
			if c.name == "equals local part" {
				err = identity.ValidatePassword(c.pw, "anagarcia.longname@example.com", "")
			}

			if (err == nil) != c.ok {
				t.Fatalf("ValidatePassword(%q) ok=%v, want %v (%v)", c.pw, err == nil, c.ok, err)
			}
		})
	}
}

func TestValidatePasswordLength(t *testing.T) {
	if identity.ValidatePasswordLength("short") != nil {
		t.Fatal("login allows any length up to the max")
	}
	if identity.ValidatePasswordLength(strings.Repeat("a", 129)) == nil {
		t.Fatal("over max must fail")
	}
}

func TestUserValidate(t *testing.T) {
	u := identity.User{Name: "Ana", Email: vo.MustEmail("ana@example.com"), PasswordHash: "$argon2id$..."}
	if err := u.Validate(); err != nil {
		t.Fatal(err)
	}
	oidc := identity.User{Name: "Ana", Email: u.Email, OIDCIssuer: "https://idp", OIDCSubject: "123"}
	if err := oidc.Validate(); err != nil || !oidc.IsOIDC() || oidc.HasLocalPassword() {
		t.Fatalf("OIDC user: %v", err)
	}
	bad := identity.User{OIDCIssuer: "https://idp"}
	var ve *domain.ValidationError
	if !errors.As(bad.Validate(), &ve) {
		t.Fatal("expected validation error")
	}
	for _, f := range []string{"name", "email", "oidc", "password"} {
		if _, ok := ve.Fields[f]; !ok {
			t.Errorf("missing error on %s: %v", f, ve.Fields)
		}
	}
}

func TestUserSettingsLimit(t *testing.T) {
	var u identity.User
	if err := u.SetSettings([]byte(`{"theme":"glassdark"}`)); err != nil {
		t.Fatal(err)
	}
	if err := u.SetSettings(make([]byte, identity.MaxSettingsBytes+1)); err == nil {
		t.Fatal("settings over 64 KiB must fail")
	}
}

func TestGroupValidate(t *testing.T) {
	g := identity.Group{ID: vo.NewID(), Name: "Casa", Currency: "EUR"}
	if err := g.Validate(); err != nil || g.Tenant().ID() != g.ID {
		t.Fatal(err)
	}
	g.Currency = "EURO"
	if g.Validate() == nil {
		t.Fatal("invalid currency must fail")
	}
}

func TestCheckRemoveMember(t *testing.T) {
	owner := identity.Membership{Role: vo.RoleOwner}
	member := identity.Membership{Role: vo.RoleUser}

	if !errors.Is(identity.CheckRemoveMember(member, owner, 2), domain.ErrForbidden) {
		t.Fatal("only owners remove members")
	}
	if identity.CheckRemoveMember(owner, owner, 1) == nil {
		t.Fatal("cannot remove the last owner")
	}
	if err := identity.CheckRemoveMember(owner, member, 1); err != nil {
		t.Fatal(err)
	}
	if err := identity.CheckRemoveMember(owner, owner, 2); err != nil {
		t.Fatal(err)
	}
}

func TestCheckDeleteGroup(t *testing.T) {
	owner := identity.Membership{Role: vo.RoleOwner}
	if !errors.Is(identity.CheckDeleteGroup(identity.Membership{Role: vo.RoleUser}, 3), domain.ErrForbidden) {
		t.Fatal("only owners delete")
	}
	if identity.CheckDeleteGroup(owner, 1) == nil {
		t.Fatal("cannot delete the last collection")
	}
	if err := identity.CheckDeleteGroup(owner, 2); err != nil {
		t.Fatal(err)
	}
}

func TestInvitationLifecycle(t *testing.T) {
	inv := identity.Invitation{
		GroupID: vo.MustTenantID(vo.NewID()), TokenHash: []byte{1},
		ExpiresAt: now.Add(time.Hour), Uses: 2,
	}
	if err := inv.ValidateNew(now); err != nil {
		t.Fatal(err)
	}

	first := inv.Consume(now)
	second := inv.Consume(now)
	third := inv.Consume(now)

	if first != nil || second != nil || !errors.Is(third, domain.ErrNotFound) || inv.Uses != 0 {
		t.Fatalf("consume sequence: %v %v %v uses=%d", first, second, third, inv.Uses)
	}
}

func TestInvitationValidation(t *testing.T) {
	expired := identity.Invitation{GroupID: vo.MustTenantID(vo.NewID()), TokenHash: []byte{1}, ExpiresAt: now.Add(-time.Minute), Uses: 1}
	if expired.Usable(now) || expired.ValidateNew(now) == nil {
		t.Fatal("expired invitation")
	}
	for _, uses := range []int{0, 101} {
		inv := identity.Invitation{GroupID: vo.MustTenantID(vo.NewID()), TokenHash: []byte{1}, ExpiresAt: now.Add(time.Hour), Uses: uses}
		if inv.ValidateNew(now) == nil {
			t.Errorf("uses=%d must fail", uses)
		}
	}
	if (&identity.Invitation{}).Validate() == nil {
		t.Fatal("empty invitation")
	}
}

func TestAuthTokenRoles(t *testing.T) {
	cases := []struct {
		role     vo.AuthRole
		required vo.AuthRole
		allowed  bool
	}{
		{vo.AuthRoleAdmin, vo.AuthRoleUser, true},
		{vo.AuthRoleUser, vo.AuthRoleUser, true},
		{vo.AuthRoleUser, vo.AuthRoleAttachments, true},
		{vo.AuthRoleUser, vo.AuthRoleAdmin, false},
		{vo.AuthRoleAttachments, vo.AuthRoleAttachments, true},
		{vo.AuthRoleAttachments, vo.AuthRoleUser, false},
		{"bogus", vo.AuthRoleAttachments, false},
	}
	for _, c := range cases {
		tok := identity.AuthToken{Role: c.role, ExpiresAt: now.Add(time.Minute)}
		if tok.Allows(c.required) != c.allowed {
			t.Errorf("%s allows %s = %v", c.role, c.required, !c.allowed)
		}
	}
	tok := identity.AuthToken{ExpiresAt: now}
	if tok.Valid(now) {
		t.Fatal("token expiring now is not valid")
	}
}

func TestSessionDuration(t *testing.T) {
	if identity.SessionDuration(false) != 7*24*time.Hour || identity.SessionDuration(true) != 28*24*time.Hour {
		t.Fatal("session TTLs")
	}
}

func TestAPIKey(t *testing.T) {
	k := identity.APIKey{Name: "CI", TokenHash: []byte{1}}
	if err := k.Validate(); err != nil || !k.Valid(now) {
		t.Fatal("key without expiry is valid")
	}
	past := now.Add(-time.Second)
	k.ExpiresAt = &past
	if k.Valid(now) {
		t.Fatal("expired key")
	}
	if (&identity.APIKey{}).Validate() == nil {
		t.Fatal("empty key")
	}
	if !identity.LooksLikeAPIKey("bh_abc") || identity.LooksLikeAPIKey("abc") {
		t.Fatal("prefix detection")
	}
}

func TestPasswordResetToken(t *testing.T) {
	tok := identity.PasswordResetToken{ExpiresAt: now.Add(time.Hour)}

	first := tok.MarkUsed(now)
	second := tok.MarkUsed(now)

	if first != nil || !errors.Is(second, domain.ErrNotFound) || tok.UsedAt == nil {
		t.Fatalf("reset token must be single use: %v %v", first, second)
	}
	expired := identity.PasswordResetToken{ExpiresAt: now.Add(-time.Second)}
	if expired.Usable(now) {
		t.Fatal("expired reset token")
	}
}
