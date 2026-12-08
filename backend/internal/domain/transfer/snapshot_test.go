package transfer_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

const hashA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const hashB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

// fixture construye una colección pequeña con todas las tablas y relaciones
// circulares (tipo -> plantilla -> ubicación -> tipo).
func fixture(t *testing.T) (transfer.Snapshot, vo.TenantID) {
	t.Helper()
	g := vo.MustTenantID(vo.NewID())
	itemT, locT, tpl := vo.NewID(), vo.NewID(), vo.NewID()
	garage, drill, battery := vo.NewID(), vo.NewID(), vo.NewID()
	parentTag, childTag := vo.NewID(), vo.NewID()
	photo, thumb := vo.NewID(), vo.NewID()
	s := transfer.Snapshot{
		EntityTypes: []entity.EntityType{
			{ID: itemT, GroupID: g, Name: "Item", DefaultTemplateID: &tpl},
			{ID: locT, GroupID: g, Name: "Location", IsLocation: true},
		},
		Tags: []taxonomy.Tag{
			{ID: parentTag, GroupID: g, Name: "Tools"},
			{ID: childTag, GroupID: g, ParentID: &parentTag, Name: "Power tools"},
		},
		Entities: []entity.Entity{
			{ID: garage, GroupID: g, TypeID: locT, Name: "Garage", Quantity: 1},
			{ID: drill, GroupID: g, TypeID: itemT, ParentID: &garage, Name: "Drill", Quantity: 1, AssetID: 7,
				Fields: []entity.Field{{ID: vo.NewID(), Name: "Voltage", Type: entity.FieldText, TextValue: "18V"}}},
			{ID: battery, GroupID: g, TypeID: itemT, ParentID: &drill, LocationID: &garage, Name: "Battery", Quantity: 2},
		},
		TagLinks: []transfer.TagLink{{EntityID: drill, TagID: childTag}},
		Templates: []taxonomy.EntityTemplate{{
			ID: tpl, GroupID: g, Name: "Tool", DefaultQuantity: 1, DefaultLocationID: &garage, DefaultTagIDs: []vo.ID{parentTag},
			Fields: []entity.Field{{ID: vo.NewID(), Name: "Warranty", Type: entity.FieldText}},
		}},
		Attachments: []media.Attachment{
			{ID: thumb, Type: media.TypeThumbnail, Path: g.String() + "/documents/" + hashB, MimeType: "image/jpeg"},
			{ID: photo, EntityID: &drill, ThumbnailID: &thumb, Type: media.TypePhoto, Primary: true, Path: g.String() + "/documents/" + hashA, MimeType: "image/jpeg"},
			{ID: vo.NewID(), EntityID: &drill, Type: media.TypeAttachment, Path: "https://example.com/manual", MimeType: media.ExternalLinkMime},
		},
		Maintenance:    []maintenance.Entry{{ID: vo.NewID(), EntityID: drill, Name: "Oil", ScheduledDate: vo.NewDateOnly(2026, 1, 2)}},
		LabelTemplates: []labeling.LabelTemplate{{ID: vo.NewID(), GroupID: g, OwnerID: vo.NewID(), Name: "Small", Width: 50, Height: 25, OutputFormat: labeling.FormatPNG, DPI: 300}},
	}
	return s, g
}

func TestRelativizeAndBlobKeys(t *testing.T) {
	s, g := fixture(t)
	if err := s.Relativize(g); err != nil {
		t.Fatal(err)
	}
	if s.Attachments[1].Path != "documents/"+hashA {
		t.Fatalf("path not relativized: %s", s.Attachments[1].Path)
	}
	if s.Attachments[2].Path != "https://example.com/manual" {
		t.Fatal("external links keep their URL")
	}
	s.Entities[0].Icon = vo.IconRef("custom:" + hashA + ".svg")
	want := []string{"documents/" + hashA, "documents/" + hashB, "icons/" + hashA + ".svg"}
	if got := s.BlobKeys(); !slices.Equal(got, want) {
		t.Fatalf("BlobKeys = %v", got)
	}
}

func TestRelativizeRejectsForeignPaths(t *testing.T) {
	s, _ := fixture(t)
	other := vo.MustTenantID(vo.NewID())
	if err := s.Relativize(other); err == nil {
		t.Fatal("paths of another collection must be rejected")
	}
}

func TestRemapRewritesEveryReference(t *testing.T) {
	s, g := fixture(t)
	if err := s.Relativize(g); err != nil {
		t.Fatal(err)
	}
	dest, owner := vo.MustTenantID(vo.NewID()), vo.NewID()
	r, err := s.Remap(dest, owner, vo.NewID)
	if err != nil {
		t.Fatal(err)
	}
	old := map[vo.ID]bool{}
	for _, e := range s.Entities {
		old[e.ID] = true
	}
	ids := map[vo.ID]bool{}
	for _, e := range r.Entities {
		if old[e.ID] || e.GroupID != dest {
			t.Fatal("entities need new ids and the destination group")
		}
		ids[e.ID] = true
	}
	battery := r.Entities[2]
	if battery.ParentID == nil || *battery.ParentID != r.Entities[1].ID || *battery.LocationID != r.Entities[0].ID {
		t.Fatal("hierarchy must point to the remapped ids")
	}
	if *r.EntityTypes[0].DefaultTemplateID != r.Templates[0].ID || *r.Templates[0].DefaultLocationID != r.Entities[0].ID {
		t.Fatal("circular references must be remapped")
	}
	if r.Templates[0].DefaultTagIDs[0] != r.Tags[0].ID || *r.Tags[1].ParentID != r.Tags[0].ID {
		t.Fatal("tag references must be remapped")
	}
	if r.TagLinks[0].EntityID != r.Entities[1].ID || r.TagLinks[0].TagID != r.Tags[1].ID {
		t.Fatal("tag links must be remapped")
	}
	if *r.Attachments[1].ThumbnailID != r.Attachments[0].ID || r.Attachments[1].Path != dest.String()+"/documents/"+hashA {
		t.Fatal("attachments must be remapped to the destination collection")
	}
	if r.LabelTemplates[0].OwnerID != owner || r.LabelTemplates[0].GroupID != dest {
		t.Fatal("label templates belong to the importing owner")
	}
	if r.Entities[1].AssetID != 7 || r.Entities[1].Fields[0].ID == s.Entities[1].Fields[0].ID {
		t.Fatal("asset ids are kept, field ids renewed")
	}
}

func TestRemapRejectsBrokenBackups(t *testing.T) {
	cases := map[string]func(s *transfer.Snapshot){
		"dangling parent": func(s *transfer.Snapshot) { id := vo.NewID(); s.Entities[1].ParentID = &id },
		"duplicated id":   func(s *transfer.Snapshot) { s.Entities[2].ID = s.Entities[1].ID },
		"zip slip path":   func(s *transfer.Snapshot) { s.Attachments[1].Path = "documents/../../etc/passwd" },
		"absolute path":   func(s *transfer.Snapshot) { s.Attachments[1].Path = "/etc/passwd" },
		"entity cycle": func(s *transfer.Snapshot) {
			a, b := s.Entities[1].ID, s.Entities[2].ID
			s.Entities[1].ParentID, s.Entities[2].ParentID, s.Entities[2].LocationID = &b, &a, nil
		},
		"tag cycle": func(s *transfer.Snapshot) { c := s.Tags[1].ID; s.Tags[0].ParentID = &c },
		"tag depth": func(s *transfer.Snapshot) {
			parent := s.Tags[1].ID
			for i := range 5 {
				id := vo.NewID()
				p := parent
				s.Tags = append(s.Tags, taxonomy.Tag{ID: id, ParentID: &p, Name: "T" + string(rune('a'+i))})
				parent = id
			}
		},
		"invalid record":       func(s *transfer.Snapshot) { s.Entities[0].Name = "" },
		"override on location": func(s *transfer.Snapshot) { g := s.Entities[0].ID; s.Entities[1].LocationID = &g },
		"thumbnail of photo":   func(s *transfer.Snapshot) { p := s.Attachments[1].ID; s.Attachments[2].ThumbnailID = &p },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			s, g := fixture(t)
			if err := s.Relativize(g); err != nil {
				t.Fatal(err)
			}
			mutate(&s)
			_, err := s.Remap(vo.MustTenantID(vo.NewID()), vo.NewID(), vo.NewID)
			if !errors.Is(err, domain.ErrValidation) {
				t.Fatalf("want validation error, got %v", err)
			}
		})
	}
}

func TestManifestCheck(t *testing.T) {
	s, g := fixture(t)
	_ = s.Relativize(g)
	m := transfer.NewManifest(&s, "1.0.0", time.Now())
	if err := m.Check(&s); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(m *transfer.Manifest){
		"other app":      func(m *transfer.Manifest) { m.App = "Homebox" },
		"future schema":  func(m *transfer.Manifest) { m.SchemaVersion = 2 },
		"wrong counts":   func(m *transfer.Manifest) { m.Counts["entities"]++ },
		"bad blob path":  func(m *transfer.Manifest) { m.Blobs = append(m.Blobs, "../secret") },
		"missing counts": func(m *transfer.Manifest) { m.Counts = nil },
	} {
		mm := transfer.NewManifest(&s, "1.0.0", time.Now())
		mutate(&mm)
		if err := mm.Check(&s); err == nil {
			t.Errorf("%s must fail", name)
		}
	}
	if len(transfer.Tables) != 10 || m.Counts["entity_fields"] != 1 || m.Counts["template_fields"] != 1 {
		t.Fatalf("10 tables with nested fields counted: %v", m.Counts)
	}
}

func TestKeys(t *testing.T) {
	g := vo.MustTenantID(vo.NewID())
	j := vo.NewID()
	for _, k := range []string{transfer.DocumentKey(g, hashA), transfer.ExportKey(g, j), transfer.ImportKey(g, j)} {
		if !strings.HasPrefix(k, g.String()+"/") {
			t.Fatalf("%s must live under the collection", k)
		}
	}
	if !transfer.ValidBlobKey("icons/"+hashA+".png") || transfer.ValidBlobKey("icons/"+hashA+".html") {
		t.Fatal("icon extensions")
	}
}

// FuzzRemap comprueba que ningún backup manipulado hace entrar en pánico
// al remapeo ni produce rutas fuera de la colección.
func FuzzRemap(f *testing.F) {
	f.Add("documents/"+hashA, 0, 1)
	f.Add("../x", 2, 2)
	f.Fuzz(func(t *testing.T, path string, parentIdx, locIdx int) {
		s, g := fixture(t)
		_ = s.Relativize(g)
		s.Attachments[1].Path = path
		n := len(s.Entities)
		if parentIdx >= 0 {
			p := s.Entities[parentIdx%n].ID
			s.Entities[2].ParentID = &p
		}
		if locIdx >= 0 {
			l := s.Entities[locIdx%n].ID
			s.Entities[2].LocationID = &l
		}
		dest := vo.MustTenantID(vo.NewID())
		r, err := s.Remap(dest, vo.NewID(), vo.NewID)
		if err != nil {
			return
		}
		for _, a := range r.Attachments {
			if a.MimeType != media.ExternalLinkMime && !strings.HasPrefix(a.Path, dest.String()+"/documents/") {
				t.Fatalf("path escaped the collection: %q", a.Path)
			}
		}
	})
}
