package reporting_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/reporting"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/entity"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/taxonomy"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/transfer"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

const docHash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// snapshot es una instantánea relativizada con todas las tablas.
func snapshot() transfer.Snapshot {
	itemT, locT, tpl := vo.NewID(), vo.NewID(), vo.NewID()
	loc, item, tag := vo.NewID(), vo.NewID(), vo.NewID()
	return transfer.Snapshot{
		EntityTypes: []entity.EntityType{
			{ID: itemT, Name: "Item", DefaultTemplateID: &tpl},
			{ID: locT, Name: "Location", IsLocation: true, Icon: "mdi:garage"},
		},
		Tags: []taxonomy.Tag{{ID: tag, Name: "Tools", Color: "#112233"}},
		Entities: []entity.Entity{
			{ID: loc, TypeID: locT, Name: "Garage", Quantity: 1},
			{
				ID: item, TypeID: itemT, ParentID: &loc, Name: "Drill", Quantity: 1, AssetID: 3, Insured: true,
				Purchase: entity.Purchase{Date: vo.NewDateOnly(2024, 2, 1), From: "Shop", Price: 10.5},
				Fields:   []entity.Field{{ID: vo.NewID(), Name: "Volts", Type: entity.FieldNumber, NumberValue: 18}},
			},
		},
		TagLinks:  []transfer.TagLink{{EntityID: item, TagID: tag}},
		Templates: []taxonomy.EntityTemplate{{ID: tpl, Name: "Tool", DefaultLocationID: &loc, DefaultTagIDs: []vo.ID{tag}}},
		Attachments: []media.Attachment{
			{ID: vo.NewID(), EntityID: &item, Type: media.TypePhoto, Primary: true, Title: "front", Path: "documents/" + docHash, MimeType: "image/jpeg"},
		},
		Maintenance: []maintenance.Entry{{ID: vo.NewID(), EntityID: item, Name: "Clean", Date: vo.NewDateOnly(2025, 1, 1), Cost: 3}},
		LabelTemplates: []labeling.LabelTemplate{{
			ID: vo.NewID(), Name: "L", Width: 50, Height: 20, CanvasData: []byte(`{"objects":[]}`), OutputFormat: labeling.FormatPNG,
			DPI: 300, SheetLayout: &labeling.SheetLayout{PageSize: labeling.PageA4, Columns: 3, Rows: 8},
		}},
	}
}

var blobContent = []byte("fake jpeg bytes")

func archive() *reporting.ZipArchive {
	return &reporting.ZipArchive{Limits: reporting.DefaultBackupLimits(64 << 20), TempDir: ""}
}

func writeBackup(t *testing.T, s transfer.Snapshot) []byte {
	t.Helper()
	m := transfer.NewManifest(&s, "test", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	var buf bytes.Buffer
	open := func(_ context.Context, key string) (io.ReadCloser, error) {
		if key != "documents/"+docHash {
			return nil, domain.ErrNotFound
		}
		return io.NopCloser(bytes.NewReader(blobContent)), nil
	}
	calls := 0
	if err := archive().Write(context.Background(), &buf, m, s, open, func(done, total int) { calls++ }); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("progress called %d times", calls)
	}
	return buf.Bytes()
}

func openBackup(data []byte) (out.Backup, error) {
	return archive().Open(context.Background(), bytes.NewReader(data))
}

func TestBackupRoundTrip(t *testing.T) {
	s := snapshot()
	b, err := openBackup(writeBackup(t, s))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	got := b.Snapshot()
	if !reflect.DeepEqual(got, s) {
		t.Fatalf("snapshot differs:\n got %+v\nwant %+v", got, s)
	}
	if m := b.Manifest(); m.SchemaVersion != 1 || m.App != "BravoHome" || len(m.Blobs) != 1 {
		t.Fatalf("manifest = %+v", m)
	}
	r, err := b.OpenBlob("documents/" + docHash)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(r)
	_ = r.Close()
	if !bytes.Equal(data, blobContent) {
		t.Fatal("blob content")
	}
	if _, err := b.OpenBlob("documents/../manifest.json"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("only manifest blobs can be opened")
	}
}

// entry es una entrada de un ZIP de prueba.
type entry struct {
	name   string
	data   []byte
	mode   fs.FileMode
	method uint16
}

func readEntries(t *testing.T, data []byte) []entry {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var es []entry
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		es = append(es, entry{name: f.Name, data: b, method: f.Method})
	}
	return es
}

func buildZip(t *testing.T, es []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range es {
		h := &zip.FileHeader{Name: e.name, Method: e.method}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(e.data)
	}
	_ = zw.Close()
	return buf.Bytes()
}

func TestBackupRejectsMaliciousArchives(t *testing.T) {
	valid := writeBackup(t, snapshot())
	base := readEntries(t, valid)
	with := func(extra ...entry) []entry { return append(append([]entry{}, base...), extra...) }
	replace := func(name string, data []byte) []entry {
		es := append([]entry{}, base...)
		for i := range es {
			if es[i].name == name {
				es[i].data = data
			}
		}
		return es
	}
	without := func(prefix string) []entry {
		var es []entry
		for _, e := range base {
			if !strings.HasPrefix(e.name, prefix) {
				es = append(es, e)
			}
		}
		return es
	}
	bomb := bytes.Repeat([]byte{0}, 8<<20) // 8 MiB de ceros: ratio ~1000:1

	cases := map[string][]entry{
		"zip slip parent":      with(entry{name: "../evil.sh", data: []byte("x")}),
		"zip slip nested":      with(entry{name: "blobs/documents/../../../evil", data: []byte("x")}),
		"absolute path":        with(entry{name: "/etc/passwd", data: []byte("x")}),
		"windows path":         with(entry{name: `C:\Windows\evil.dll`, data: []byte("x")}),
		"backslash traversal":  with(entry{name: `blobs\..\..\evil`, data: []byte("x")}),
		"symlink":              with(entry{name: "blobs/documents/" + strings.Repeat("c", 64), data: []byte("/etc/passwd"), mode: fs.ModeSymlink | 0o777}),
		"unexpected file":      with(entry{name: "data/users.json", data: []byte("[]")}),
		"zip bomb ratio":       with(entry{name: "blobs/documents/" + strings.Repeat("d", 64), data: bomb, method: zip.Deflate}),
		"duplicated entry":     with(entry{name: "manifest.json", data: base[0].data}),
		"missing table":        without("data/tags.json"),
		"missing blob":         without("blobs/"),
		"unlisted blob":        with(entry{name: "blobs/documents/" + strings.Repeat("e", 64), data: []byte("x")}),
		"unknown json field":   replace("data/tags.json", []byte(`[{"id":"`+vo.NewID().String()+`","name":"x","admin":true}]`)),
		"counts mismatch":      replace("data/tags.json", []byte(`[]`)),
		"malformed manifest":   replace("manifest.json", []byte(`{`)),
		"foreign manifest app": replace("manifest.json", bytes.Replace(base[0].data, []byte(`"BravoHome"`), []byte(`"Other"`), 1)),
		"not a zip":            nil,
	}
	for name, es := range cases {
		t.Run(name, func(t *testing.T) {
			data := []byte("PK\x03\x04 garbage")
			if es != nil {
				data = buildZip(t, es)
			}
			b, err := openBackup(data)
			if err == nil {
				_ = b.Close()
				t.Fatal("malicious backup accepted")
			}
			if !errors.Is(err, domain.ErrValidation) {
				t.Fatalf("want validation error, got %v", err)
			}
		})
	}
}

func TestBackupSizeLimit(t *testing.T) {
	a := &reporting.ZipArchive{Limits: reporting.DefaultBackupLimits(1024)}
	_, err := a.Open(context.Background(), bytes.NewReader(make([]byte, 2048)))
	if !errors.Is(err, out.ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
}

func TestCheckEntryName(t *testing.T) {
	ok := []string{"manifest.json", "data/entities.json", "blobs/documents/" + docHash, "blobs/icons/" + docHash + ".svg", "data/"}
	bad := []string{"", "manifest.json/", "./manifest.json", "data/../manifest.json", "blobs/documents/" + docHash + "/x", "blobs/icons/" + docHash + ".html", "DATA/entities.json"}
	for _, n := range ok {
		if err := reporting.CheckEntryName(n); err != nil {
			t.Errorf("%q rejected: %v", n, err)
		}
	}
	for _, n := range bad {
		if reporting.CheckEntryName(n) == nil {
			t.Errorf("%q accepted", n)
		}
	}
}

// FuzzBackupOpen: ningún ZIP arbitrario provoca pánico, y si se acepta, sus
// blobs solo pueden abrirse con rutas válidas.
func FuzzBackupOpen(f *testing.F) {
	f.Add(writeBackup(&testing.T{}, snapshot()))
	f.Add([]byte("PK\x05\x06" + strings.Repeat("\x00", 18)))
	f.Fuzz(func(t *testing.T, data []byte) {
		b, err := openBackup(data)
		if err != nil {
			return
		}
		defer func() { _ = b.Close() }()
		for _, k := range b.Manifest().Blobs {
			if !transfer.ValidBlobKey(k) {
				t.Fatalf("invalid blob key accepted: %q", k)
			}
		}
	})
}
