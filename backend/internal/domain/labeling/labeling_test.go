package labeling_test

import (
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func validTemplate() labeling.LabelTemplate {
	return labeling.LabelTemplate{
		GroupID: vo.MustTenantID(vo.NewID()), OwnerID: vo.NewID(), Name: "Caja 50x25",
		Width: 50, Height: 25, OutputFormat: labeling.FormatPNG, DPI: 300,
		CanvasData: []byte(`{"objects":[]}`),
	}
}

func TestLabelTemplateValidate(t *testing.T) {
	tpl := validTemplate()
	if err := tpl.Validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*labeling.LabelTemplate){
		"zero width":     func(t *labeling.LabelTemplate) { t.Width = 0 },
		"huge height":    func(t *labeling.LabelTemplate) { t.Height = 1001 },
		"bad format":     func(t *labeling.LabelTemplate) { t.OutputFormat = "svg" },
		"low dpi":        func(t *labeling.LabelTemplate) { t.DPI = 10 },
		"no owner":       func(t *labeling.LabelTemplate) { t.OwnerID = vo.NilID },
		"canvas too big": func(t *labeling.LabelTemplate) { t.CanvasData = make([]byte, labeling.MaxCanvasBytes+1) },
		"bad sheet":      func(t *labeling.LabelTemplate) { t.SheetLayout = &labeling.SheetLayout{PageSize: "B5"} },
	}
	for name, mutate := range cases {
		tpl := validTemplate()
		mutate(&tpl)
		if tpl.Validate() == nil {
			t.Errorf("%s must fail", name)
		}
	}
}

func TestLabelTemplateVisibility(t *testing.T) {
	tpl := validTemplate()
	other := vo.NewID()
	if !tpl.VisibleTo(tpl.OwnerID) || tpl.VisibleTo(other) {
		t.Fatal("private template visible only to owner")
	}
	tpl.IsShared = true
	if !tpl.VisibleTo(other) || tpl.EditableBy(other) || !tpl.EditableBy(tpl.OwnerID) {
		t.Fatal("shared templates are visible but only the owner edits")
	}
}

func TestSheetLayout(t *testing.T) {
	a4 := labeling.SheetLayout{PageSize: labeling.PageA4, Columns: 3, Rows: 8}
	if err := a4.Validate(); err != nil || a4.LabelsPerSheet() != 24 {
		t.Fatal(err)
	}
	if w, h := a4.Dimensions(); w != 210 || h != 297 {
		t.Fatal("A4 size")
	}
	letter := labeling.SheetLayout{PageSize: labeling.PageLetter}
	if w, _ := letter.Dimensions(); w != 215.9 {
		t.Fatal("Letter size")
	}
	custom := labeling.SheetLayout{PageSize: labeling.PageCustom, PageWidth: 100, PageHeight: 50, Columns: 1, Rows: 1}
	if err := custom.Validate(); err != nil {
		t.Fatal(err)
	}
	if w, h := custom.Dimensions(); w != 100 || h != 50 {
		t.Fatal("custom size")
	}
	bad := labeling.SheetLayout{PageSize: labeling.PageCustom, Columns: 0, Rows: 101, MarginTop: -1, GutterX: -1}
	if bad.Validate() == nil {
		t.Fatal("invalid custom sheet")
	}
}

func TestRenderLimits(t *testing.T) {
	if labeling.CheckRenderCount(500) != nil || labeling.CheckRenderCount(501) == nil || labeling.CheckRenderCount(0) == nil {
		t.Fatal("render count 1..500")
	}
	if labeling.CheckAssetRange(1, 1000) != nil || labeling.CheckAssetRange(1, 1001) == nil {
		t.Fatal("asset range up to 1000")
	}
	if labeling.CheckAssetRange(0, 5) == nil || labeling.CheckAssetRange(5, 4) == nil {
		t.Fatal("invalid asset ranges")
	}
	if labeling.CheckCopies([]int{100, 100}) != nil {
		t.Fatal("200 copies allowed")
	}
	if labeling.CheckCopies([]int{101}) == nil || labeling.CheckCopies([]int{0}) == nil {
		t.Fatal("copies per item 1..100")
	}
	if labeling.CheckCopies([]int{100, 100, 100, 100, 100, 1}) == nil {
		t.Fatal("more than 500 copies in total")
	}
}

func TestBarcodeFormats(t *testing.T) {
	if len(labeling.BarcodeFormats) != 7 {
		t.Fatal("7 barcode formats")
	}
	if !labeling.BarcodeFormat("ean13").Valid() || labeling.BarcodeFormat("pdf417").Valid() {
		t.Fatal("format validation")
	}
	if !labeling.FormatPDF.Valid() {
		t.Fatal("pdf output")
	}
}

func TestRenderText(t *testing.T) {
	values := map[labeling.Placeholder]string{"name": "Taladro", "asset_id": "000-001", "evil": "x"}
	cases := []struct{ in, want string }{
		{"{{name}} #{{ asset_id }}", "Taladro #000-001"},
		{"{{unknown}}", "{{unknown}}"},
		{"{{evil}}", "{{evil}}"},
		{"{{location}}", "{{location}}"},
		{"no placeholders", "no placeholders"},
		{"unclosed {{name", "unclosed {{name"},
		{"{{name}}{{name}}", "TaladroTaladro"},
	}
	for _, c := range cases {
		if got := labeling.RenderText(c.in, values); got != c.want {
			t.Errorf("RenderText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if len(labeling.Placeholders) != 17 {
		t.Fatal("17 placeholders")
	}
}

func FuzzRenderText(f *testing.F) {
	f.Add("{{name}} {{", "Taladro")
	f.Fuzz(func(t *testing.T, tmpl, name string) {
		// No debe entrar en pánico ni crecer sin límite.
		out := labeling.RenderText(tmpl, map[labeling.Placeholder]string{"name": name})
		if len(out) > len(tmpl)*(len(name)+1)+len(tmpl) {
			t.Fatalf("unexpected growth: %d -> %d", len(tmpl), len(out))
		}
	})
}
