package labeling

import (
	"errors"
	"strings"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func TestValidGTINChecksum(t *testing.T) {
	valid := []string{"96385074", "036000291452", "5901234123457", "4006381333931", "10012345678902"}
	for _, c := range valid {
		if !ValidGTINChecksum(c) {
			t.Errorf("%s should be valid", c)
		}
	}
	for _, c := range []string{"5901234123458", "036000291453", "1", "abcdefgh"} {
		if ValidGTINChecksum(c) {
			t.Errorf("%s should be invalid", c)
		}
	}
}

func TestParseProductCode(t *testing.T) {
	if code, err := ParseProductCode(" 5901234123457 "); err != nil || code != "5901234123457" {
		t.Fatalf("got %q, %v", code, err)
	}
	for _, bad := range []string{"", "123", "59012341234X7", "5901234123458", "590123412345712345"} {
		if _, err := ParseProductCode(bad); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("%q: want validation error, got %v", bad, err)
		}
	}
}

func TestCheckBarcodeContent(t *testing.T) {
	ok := map[BarcodeFormat]string{
		"qr": "https://x/a/000-001", "datamatrix": "x", "code128": "BH-000-001", "code39": "abc-123",
		"ean13": "590123412345", "ean8": "96385074", "upca": "036000291452",
	}
	for f, d := range ok {
		if err := CheckBarcodeContent(f, d); err != nil {
			t.Errorf("%s(%q): %v", f, d, err)
		}
	}
	bad := map[BarcodeFormat]string{
		"qr": strings.Repeat("x", MaxQRBytes+1), "code128": "ñ", "code39": "a_b",
		"ean13": "5901234123458", "ean8": "12", "upca": "abc", "pdf417": "x",
	}
	for f, d := range bad {
		if err := CheckBarcodeContent(f, d); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("%s(%q): want validation error, got %v", f, d, err)
		}
	}
	if err := CheckBarcodeContent("qr", ""); err == nil {
		t.Error("empty data must be rejected")
	}
}

func TestPresetsAreValidAndSheetsFitThePage(t *testing.T) {
	seen := map[string]bool{}
	brands := map[string]bool{}
	for _, p := range Presets {
		if seen[p.ID] {
			t.Errorf("duplicate preset %s", p.ID)
		}
		seen[p.ID], brands[p.Brand] = true, true
		tmpl := LabelTemplate{GroupID: vo.MustTenantID(vo.NewID()), OwnerID: vo.NewID(), Name: p.Name, Width: p.Width, Height: p.Height,
			OutputFormat: FormatPDF, DPI: 300, SheetLayout: p.Sheet}
		if err := tmpl.Validate(); err != nil {
			t.Errorf("%s: %v", p.ID, err)
		}
		if s := p.Sheet; s != nil {
			pw, ph := s.Dimensions()
			w := s.MarginLeft + float64(s.Columns)*p.Width + float64(s.Columns-1)*s.GutterX
			h := s.MarginTop + float64(s.Rows)*p.Height + float64(s.Rows-1)*s.GutterY
			if w > pw+0.01 || h > ph+0.01 {
				t.Errorf("%s does not fit its page: %.1fx%.1f > %.1fx%.1f", p.ID, w, h, pw, ph)
			}
		}
	}
	for _, b := range []string{"Avery", "Brother", "Dymo", "Brady", "Zebra"} {
		if !brands[b] {
			t.Errorf("missing brand %s", b)
		}
	}
	if _, ok := FindPreset("avery-5160"); !ok {
		t.Error("FindPreset")
	}
}
