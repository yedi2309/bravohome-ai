package dto_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
	"github.com/yedi2309/bravohome-ai/backend/internal/shared"
)

var now = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

func fields(t *testing.T, err error) map[string]string {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError, got %v", err)
	}
	return ve.Fields
}

func TestActor(t *testing.T) {
	owner := dto.Actor{UserID: vo.NewID(), Tenant: vo.MustTenantID(vo.NewID()), Role: vo.RoleOwner, TokenRole: vo.AuthRoleUser}
	member := owner
	member.Role = vo.RoleUser

	if owner.RequireOwner() != nil || !errors.Is(member.RequireOwner(), domain.ErrForbidden) {
		t.Fatal("owner check")
	}
	if !errors.Is((dto.Actor{}).RequireOwner(), domain.ErrUnauthorized) {
		t.Fatal("empty actor is unauthorized")
	}
	attachments := owner
	attachments.TokenRole = vo.AuthRoleAttachments
	if owner.RequireUserToken() != nil || !errors.Is(attachments.RequireUserToken(), domain.ErrForbidden) {
		t.Fatal("attachments tokens cannot use the API")
	}
}

func TestRegisterCmd(t *testing.T) {
	ok := dto.RegisterCmd{Name: "Ana", Email: "ana@example.com", Password: "correct horse battery"}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}

	got := fields(t, dto.RegisterCmd{Name: " ", Email: "nope", Password: "short"}.Validate())

	for _, f := range []string{"name", "email", "password"} {
		if _, ok := got[f]; !ok {
			t.Errorf("missing error on %s: %v", f, got)
		}
	}
	sameAsEmail := dto.RegisterCmd{Name: "Ana", Email: "ana.garcia@example.com", Password: "ana.garcia@example.com"}
	if sameAsEmail.Validate() == nil {
		t.Fatal("password equal to email must fail")
	}
}

func TestLoginCmd(t *testing.T) {
	if (dto.LoginCmd{Username: "a@b.co", Password: "x"}).Validate() != nil {
		t.Fatal("login accepts short existing passwords")
	}
	if (dto.LoginCmd{}).Validate() == nil {
		t.Fatal("empty login")
	}
	if (dto.LoginCmd{Username: "a", Password: strings.Repeat("x", 129)}).Validate() == nil {
		t.Fatal("over-long password is rejected before hashing")
	}
}

func TestPasswordCommands(t *testing.T) {
	reset := dto.ResetPasswordCmd{Token: strings.Repeat("t", 20), Password: "a long new passphrase"}
	if reset.Validate() != nil {
		t.Fatal("valid reset")
	}
	if (dto.ResetPasswordCmd{Token: "short", Password: "a long new passphrase"}).Validate() == nil {
		t.Fatal("short token")
	}
	change := dto.ChangePasswordCmd{Current: "old password here", New: "old password here"}
	if _, ok := fields(t, change.Validate())["new"]; !ok {
		t.Fatal("new must differ")
	}
	if (dto.ChangePasswordCmd{Current: "x", New: "a long new passphrase"}).Validate() != nil {
		t.Fatal("valid change")
	}
}

func TestOIDCCallbackCmd(t *testing.T) {
	ok := dto.OIDCCallbackCmd{Code: "c", State: "s", ExpectedState: "s", Nonce: "n", PKCEVerifier: "v"}
	if ok.Validate() != nil {
		t.Fatal("valid callback")
	}
	mismatch := ok
	mismatch.ExpectedState = "other"
	missing := ok
	missing.PKCEVerifier = ""
	if !errors.Is(mismatch.Validate(), domain.ErrUnauthorized) || !errors.Is(missing.Validate(), domain.ErrUnauthorized) {
		t.Fatal("state mismatch and missing verifier are unauthorized")
	}
}

func TestCreateAPIKeyCmd(t *testing.T) {
	future, past := now.Add(time.Hour), now.Add(-time.Hour)
	if (dto.CreateAPIKeyCmd{Name: "CI", ExpiresAt: &future}).Validate(now) != nil {
		t.Fatal("valid key")
	}
	if (dto.CreateAPIKeyCmd{Name: "", ExpiresAt: &past}).Validate(now) == nil {
		t.Fatal("invalid key")
	}
}

func TestUpdateUserAndGroupCmds(t *testing.T) {
	if (dto.UpdateUserCmd{Name: "Ana", Email: "ana@example.com"}).Validate() != nil {
		t.Fatal("valid user update")
	}
	if (dto.UpdateUserCmd{Name: "", Email: "x"}).Validate() == nil {
		t.Fatal("invalid user update")
	}
	if (dto.GroupUpsertCmd{Name: "Casa", Currency: "eur"}).Validate() != nil || (dto.GroupUpsertCmd{Name: "Casa"}).Validate() != nil {
		t.Fatal("valid group")
	}
	if (dto.GroupUpsertCmd{Name: "", Currency: "EURO"}).Validate() == nil {
		t.Fatal("invalid group")
	}
}

func TestCreateInvitationCmd(t *testing.T) {
	if (dto.CreateInvitationCmd{Uses: 5, ExpiresAt: now.Add(time.Hour)}).Validate(now) != nil {
		t.Fatal("valid invitation")
	}
	if (dto.CreateInvitationCmd{Uses: 101, ExpiresAt: now}).Validate(now) == nil {
		t.Fatal("invalid invitation")
	}
}

func TestNewEntityQueryDefaults(t *testing.T) {
	q, err := dto.NewEntityQuery(dto.RawEntityQuery{Q: "  taladro  "})

	if err != nil || q.Text != "taladro" || q.OrderBy != dto.OrderByName || q.Descending {
		t.Fatalf("defaults: %+v %v", q, err)
	}
	if q.Page.Number != 1 || q.Page.Size != shared.DefaultPageSize {
		t.Fatalf("page defaults: %+v", q.Page)
	}
}

func TestNewEntityQueryAssetSearch(t *testing.T) {
	q, err := dto.NewEntityQuery(dto.RawEntityQuery{Q: "#12", OrderBy: "assetId", OrderDirection: "DESC", PageSize: 5000})

	if err != nil || q.AssetID == nil || *q.AssetID != 12 || q.Text != "" {
		t.Fatalf("asset search: %+v %v", q, err)
	}
	if !q.Descending || q.OrderBy != dto.OrderByAssetID || q.Page.Size != shared.MaxPageSize {
		t.Fatalf("ordering/page: %+v", q)
	}
	hashtag, _ := dto.NewEntityQuery(dto.RawEntityQuery{Q: "#garaje"})
	if hashtag.AssetID != nil || hashtag.Text != "#garaje" {
		t.Fatal("non-numeric hashtag stays as text")
	}
}

func TestNewEntityQueryFields(t *testing.T) {
	q, err := dto.NewEntityQuery(dto.RawEntityQuery{Fields: []string{"Color=rojo", " Voltaje =18=V"}})

	if err != nil || len(q.Fields) != 2 || q.Fields[1].Name != "Voltaje" || q.Fields[1].Value != "18=V" {
		t.Fatalf("fields: %+v %v", q.Fields, err)
	}
}

func TestNewEntityQueryRejects(t *testing.T) {
	many := make([]vo.ID, dto.MaxQueryListItems+1)
	raw := dto.RawEntityQuery{
		Q:                strings.Repeat("x", dto.MaxQueryTextLength+1),
		TagIDs:           many,
		ParentIDs:        many,
		EntityTypeIDs:    many,
		Fields:           []string{"=x", "noequals"},
		OnlyWithPhoto:    true,
		OnlyWithoutPhoto: true,
		OrderBy:          "price; DROP TABLE",
		OrderDirection:   "sideways",
	}

	got := fields(t, func() error { _, err := dto.NewEntityQuery(raw); return err }())

	for _, f := range []string{"q", "tags", "parentIds", "entityTypeIds", "fields", "onlyWithPhoto", "orderBy", "orderDirection"} {
		if _, ok := got[f]; !ok {
			t.Errorf("missing error on %s: %v", f, got)
		}
	}
	tooManyFields := make([]string, dto.MaxQueryListItems+1)
	for i := range tooManyFields {
		tooManyFields[i] = "a=b"
	}
	if _, err := dto.NewEntityQuery(dto.RawEntityQuery{Fields: tooManyFields}); err == nil {
		t.Fatal("too many field filters")
	}
}

func TestUploadAttachmentCmd(t *testing.T) {
	ok := dto.UploadAttachmentCmd{Type: media.TypePhoto, Primary: true, Size: 10}
	if ok.Validate() != nil {
		t.Fatal("valid upload")
	}
	for name, c := range map[string]dto.UploadAttachmentCmd{
		"thumbnail upload": {Type: media.TypeThumbnail, Size: 1},
		"primary manual":   {Type: media.TypeManual, Primary: true, Size: 1},
		"empty file":       {Type: media.TypeReceipt},
		"long title":       {Type: media.TypeReceipt, Size: 1, Title: strings.Repeat("x", 256)},
	} {
		if c.Validate() == nil {
			t.Errorf("%s must fail", name)
		}
	}
}

func TestLabelCommands(t *testing.T) {
	ids := []vo.ID{vo.NewID(), vo.NewID()}
	if (dto.RenderCmd{EntityIDs: ids, Format: labeling.FormatPDF}).Validate() != nil {
		t.Fatal("valid render")
	}
	if (dto.RenderCmd{Format: "svg", SkipLabels: -1}).Validate() == nil {
		t.Fatal("invalid render")
	}
	if (dto.RenderAssetsCmd{From: 1, To: 1001}).Validate() == nil {
		t.Fatal("asset range limit")
	}
	if (dto.PrintCmd{EntityIDs: ids, Copies: []int{1, 2}}).Validate() != nil {
		t.Fatal("valid print")
	}
	if (dto.PrintCmd{EntityIDs: ids, Copies: []int{1}}).Validate() == nil {
		t.Fatal("copies must match entities")
	}
}

func TestLocationIconCmd(t *testing.T) {
	if (dto.LocationIconCmd{Iconify: "mdi:sofa"}).Validate() != nil || (dto.LocationIconCmd{Data: "data:image/png;base64,AA"}).Validate() != nil {
		t.Fatal("valid icon sources")
	}
	for _, c := range []dto.LocationIconCmd{{}, {Iconify: "mdi:sofa", Data: "x"}, {Iconify: "javascript:x()"}} {
		if c.Validate() == nil {
			t.Errorf("%+v must fail", c)
		}
	}
}

func TestAILookupCmd(t *testing.T) {
	if (dto.AILookupCmd{Prompt: "taladro bosch", ExistingTags: []string{"Herramientas"}, Language: "es"}).Validate() != nil {
		t.Fatal("valid lookup")
	}
	tags := make([]string, dto.MaxAIExistingTags+1)
	got := fields(t, dto.AILookupCmd{Prompt: strings.Repeat("x", 2001), ExistingTags: tags, Language: strings.Repeat("x", 40)}.Validate())
	for _, f := range []string{"prompt", "existingTags", "language"} {
		if _, ok := got[f]; !ok {
			t.Errorf("missing error on %s", f)
		}
	}
	if (dto.AILookupCmd{Prompt: "   "}).Validate() == nil {
		t.Fatal("blank prompt")
	}
	if (dto.AILookupCmd{Prompt: "x", ExistingTags: []string{strings.Repeat("t", 256)}}).Validate() == nil {
		t.Fatal("long tag")
	}
}

func TestPictureLookupCmd(t *testing.T) {
	if (dto.PictureLookupCmd{Image: []byte{1}, MimeType: "image/jpeg"}).Validate() != nil {
		t.Fatal("valid picture")
	}
	for name, c := range map[string]dto.PictureLookupCmd{
		"empty": {MimeType: "image/jpeg"},
		"svg":   {Image: []byte{1}, MimeType: "image/svg+xml"},
		"html":  {Image: []byte{1}, MimeType: "text/html"},
		"huge":  {Image: make([]byte, media.MaxAIImageBytes+1), MimeType: "image/png"},
	} {
		if c.Validate() == nil {
			t.Errorf("%s must fail", name)
		}
	}
}
