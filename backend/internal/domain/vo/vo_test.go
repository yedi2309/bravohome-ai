package vo_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func TestNewIDIsVersion4AndUnique(t *testing.T) {
	seen := map[vo.ID]bool{}
	for range 1000 {
		id := vo.NewID()
		if id[6]>>4 != 4 || id[8]>>6 != 0b10 {
			t.Fatalf("not a v4 RFC 9562 UUID: %s", id)
		}
		if seen[id] {
			t.Fatal("duplicate ID")
		}
		seen[id] = true
	}
}

func TestIDRoundTrip(t *testing.T) {
	id := vo.NewID()

	parsed, err := vo.ParseID(id.String())

	if err != nil || parsed != id {
		t.Fatalf("round trip failed: %v %s != %s", err, parsed, id)
	}
	text, _ := id.MarshalText()
	var back vo.ID
	if err := back.UnmarshalText(text); err != nil || back != id {
		t.Fatal("text round trip failed")
	}
}

func TestParseIDRejectsInvalid(t *testing.T) {
	for _, s := range []string{"", "not-a-uuid", "123e4567e89b12d3a456426614174000",
		"123e4567-e89b-12d3-a456-42661417400g", "123e4567-e89b-12d3-a456_426614174000"} {
		if _, err := vo.ParseID(s); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("ParseID(%q) should fail", s)
		}
	}
	var id vo.ID
	if err := id.UnmarshalText([]byte("x")); err == nil {
		t.Error("UnmarshalText should fail")
	}
}

func TestIDHelpers(t *testing.T) {
	if !vo.NilID.IsZero() || vo.IDPtr(vo.NilID) != nil {
		t.Fatal("nil ID helpers")
	}
	id := vo.MustParseID("123e4567-e89b-42d3-a456-426614174000")
	if p := vo.IDPtr(id); p == nil || *p != id {
		t.Fatal("IDPtr")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("MustParseID should panic")
		}
	}()
	vo.MustParseID("bad")
}

func TestTenantID(t *testing.T) {
	if _, err := vo.NewTenantID(vo.NilID); err == nil {
		t.Fatal("zero tenant must be rejected")
	}
	id := vo.NewID()
	tn, err := vo.ParseTenantID(id.String())
	if err != nil || tn.ID() != id || tn.String() != id.String() || tn.IsZero() {
		t.Fatal("ParseTenantID")
	}
	if _, err := vo.ParseTenantID("nope"); err == nil {
		t.Fatal("invalid tenant must fail")
	}
	var zero vo.TenantID
	if !zero.IsZero() {
		t.Fatal("zero value must be zero")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("MustTenantID should panic on zero")
		}
	}()
	vo.MustTenantID(vo.NilID)
}

func TestAssetIDFormatAndParse(t *testing.T) {
	cases := []struct {
		in   string
		want vo.AssetID
		str  string
	}{
		{"000-001", 1, "000-001"},
		{"1", 1, "000-001"},
		{"#1", 1, "000-001"},
		{" 42 ", 42, "000-042"},
		{"123-456", 123456, "123-456"},
		{"1234567", 1234567, "1234-567"},
		{"0", 0, "000-000"},
	}
	for _, c := range cases {
		got, err := vo.ParseAssetID(c.in)
		if err != nil || got != c.want || got.String() != c.str {
			t.Errorf("ParseAssetID(%q) = %v (%s), %v; want %v (%s)", c.in, got, got, err, c.want, c.str)
		}
	}
	if vo.AssetID(-5).String() != "-000-005" {
		t.Error("negative formatting")
	}
}

func TestAssetIDRejectsInvalid(t *testing.T) {
	for _, s := range []string{"", "#", "abc", "1-2-3", "-1", "1-", "99999999999999999999"} {
		if _, err := vo.ParseAssetID(s); err == nil {
			t.Errorf("ParseAssetID(%q) should fail", s)
		}
	}
}

func TestAssetIDHelpersAndText(t *testing.T) {
	a := vo.AssetID(9)
	if a.IsZero() || a.Int64() != 9 || a.Next() != 10 {
		t.Fatal("helpers")
	}
	text, _ := a.MarshalText()
	var b vo.AssetID
	if err := b.UnmarshalText(text); err != nil || b != a {
		t.Fatal("text round trip")
	}
	if err := b.UnmarshalText([]byte("x")); err == nil {
		t.Fatal("UnmarshalText should fail")
	}
}

func FuzzParseAssetID(f *testing.F) {
	for _, s := range []string{"000-001", "#12", "1-", "123-456"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		a, err := vo.ParseAssetID(s)
		if err != nil {
			return
		}
		// Toda forma aceptada debe reformatearse y volver a parsearse igual.
		again, err := vo.ParseAssetID(a.String())
		if err != nil || again != a {
			t.Fatalf("not stable: %q -> %v -> %q", s, a, a.String())
		}
	})
}

func TestDateOnly(t *testing.T) {
	d, err := vo.ParseDateOnly("2024-02-29")
	if err != nil || d.String() != "2024-02-29" || d.Time().Location() != time.UTC || d.Time().Hour() != 0 {
		t.Fatalf("parse: %v %v", d, err)
	}
	rfc, err := vo.ParseDateOnly("2024-02-29T23:30:00-05:00")
	if err != nil || !rfc.Equal(d) {
		t.Fatalf("RFC 3339 should keep the calendar date: %v %v", rfc, err)
	}
	empty, err := vo.ParseDateOnly("")
	if err != nil || !empty.IsZero() || empty.String() != "" {
		t.Fatal("empty date")
	}
	for _, bad := range []string{"2024-13-01", "29/02/2024", "2024-02-30", "2024-02-29Tjunk"} {
		if _, err := vo.ParseDateOnly(bad); err == nil {
			t.Errorf("ParseDateOnly(%q) should fail", bad)
		}
	}
}

func TestDateOfIgnoresTimeZoneShift(t *testing.T) {
	madrid := time.FixedZone("CET", 3600)
	local := time.Date(2024, 5, 1, 0, 30, 0, 0, madrid) // 2024-04-30 23:30 UTC

	d := vo.DateOf(local)

	if d.String() != "2024-05-01" {
		t.Fatalf("expected the local calendar day, got %s", d)
	}
	if !vo.DateOf(time.Time{}).IsZero() {
		t.Fatal("zero time must map to zero date")
	}
}

func TestDateOnlyComparisonsAndText(t *testing.T) {
	a := vo.NewDateOnly(2024, 1, 1)
	b := a.AddDays(1)
	if !a.Before(b) || !b.After(a) || a.Equal(b) {
		t.Fatal("comparisons")
	}
	text, _ := b.MarshalText()
	var c vo.DateOnly
	if err := c.UnmarshalText(text); err != nil || !c.Equal(b) {
		t.Fatal("text round trip")
	}
	if err := c.UnmarshalText([]byte("x")); err == nil {
		t.Fatal("UnmarshalText should fail")
	}
}

func TestEmail(t *testing.T) {
	e, err := vo.ParseEmail("  Ana.Garcia@Example.COM ")
	if err != nil || e.String() != "ana.garcia@example.com" || e.LocalPart() != "ana.garcia" || e.IsZero() {
		t.Fatalf("normalize: %v %v", e, err)
	}
	long := strings.Repeat("a", 250) + "@x.io"
	for _, bad := range []string{"", "ana", "ana@", "@x.com", "Ana <ana@x.com>", "ana@localhost", long} {
		if _, err := vo.ParseEmail(bad); err == nil {
			t.Errorf("ParseEmail(%q) should fail", bad)
		}
	}
	defer func() {
		if recover() == nil {
			t.Fatal("MustEmail should panic")
		}
	}()
	vo.MustEmail("bad")
}

func TestEmailLocalPartWithoutAt(t *testing.T) {
	var e vo.Email
	if e.LocalPart() != "" || !e.IsZero() {
		t.Fatal("zero email")
	}
}

func TestCurrencyCode(t *testing.T) {
	c, err := vo.ParseCurrencyCode(" eur ")
	if err != nil || c != "EUR" || c.String() != "EUR" {
		t.Fatalf("currency: %v %v", c, err)
	}
	for _, bad := range []string{"", "EU", "EURO", "E1R", "€UR"} {
		if _, err := vo.ParseCurrencyCode(bad); err == nil {
			t.Errorf("ParseCurrencyCode(%q) should fail", bad)
		}
	}
}

func TestRoles(t *testing.T) {
	r, err := vo.ParseMembershipRole("owner")
	if err != nil || !r.IsOwner() || r.String() != "owner" {
		t.Fatal("owner role")
	}
	if _, err := vo.ParseMembershipRole("admin"); err == nil {
		t.Fatal("admin is not a membership role")
	}
	if vo.RoleUser.IsOwner() {
		t.Fatal("user is not owner")
	}
	for _, ar := range []vo.AuthRole{vo.AuthRoleAdmin, vo.AuthRoleUser, vo.AuthRoleAttachments} {
		if !ar.Valid() || ar.String() == "" {
			t.Errorf("%s should be valid", ar)
		}
	}
	if vo.AuthRole("root").Valid() {
		t.Fatal("unknown auth role")
	}
}

func TestIconRef(t *testing.T) {
	hash := strings.Repeat("a", 64)
	cases := []struct {
		in    string
		valid bool
	}{
		{"", true},
		{"mdi:sofa", true},
		{"mdi:washing-machine", true},
		{"material-symbols:home_outline", true},
		{"custom:" + hash + ".svg", true},
		{"custom:" + hash + ".exe", false},
		{"custom:../../etc/passwd", false},
		{"javascript:alert(1)", false},
		{"MDI:Sofa", false},
		{"sofa", false},
		{"mdi:" + strings.Repeat("a", 200), false},
	}
	for _, c := range cases {
		_, err := vo.ParseIconRef(c.in)
		if (err == nil) != c.valid {
			t.Errorf("ParseIconRef(%q) valid=%v, want %v (%v)", c.in, err == nil, c.valid, err)
		}
	}
}

func TestIconRefAccessors(t *testing.T) {
	hash := strings.Repeat("b", 64)
	custom, _ := vo.ParseIconRef("custom:" + hash + ".png")
	if !custom.IsCustom() {
		t.Fatal("custom")
	}
	if f, ok := custom.CustomFile(); !ok || f != hash+".png" || !vo.ValidCustomIconFile(f) {
		t.Fatal("CustomFile")
	}
	if _, _, ok := custom.Iconify(); ok {
		t.Fatal("custom is not iconify")
	}
	mdi := vo.IconRef("mdi:sofa")
	if p, n, ok := mdi.Iconify(); !ok || p != "mdi" || n != "sofa" || mdi.String() != "mdi:sofa" {
		t.Fatal("Iconify")
	}
	if _, _, ok := vo.IconRef("").Iconify(); ok {
		t.Fatal("empty icon")
	}
	if vo.ValidCustomIconFile("x.svg") {
		t.Fatal("short hash")
	}
}
