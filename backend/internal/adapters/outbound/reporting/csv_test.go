package reporting_test

import (
	"bytes"
	"encoding/csv"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/reporting"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func TestNeutralize(t *testing.T) {
	for _, s := range []string{"=HYPERLINK(\"http://evil\")", "+1", "-1+2", "@SUM(A1)", "\tx", "\rx"} {
		if got := reporting.Neutralize(s); got != "'"+s {
			t.Errorf("Neutralize(%q) = %q", s, got)
		}
	}
	for _, s := range []string{"", "Drill", "100", "a=b"} {
		if reporting.Neutralize(s) != s {
			t.Errorf("%q must not change", s)
		}
	}
}

func TestPathEncoding(t *testing.T) {
	segs := []string{"Garage", "Cajón 1/2", `Back\slash`, "A;B"}
	enc := reporting.JoinPath(segs, ';')
	if got := reporting.SplitPath(enc); !reflect.DeepEqual(got, segs) {
		t.Fatalf("SplitPath(%q) = %q", enc, got)
	}
	tags := reporting.SplitTags(`Hogar/Cocina; Importante ;Rojo\;Verde;;`)
	want := [][]string{{"Hogar", "Cocina"}, {"Importante"}, {"Rojo;Verde"}}
	if !reflect.DeepEqual(tags, want) {
		t.Fatalf("SplitTags = %q", tags)
	}
}

func sampleRows() []dto.InventoryRow {
	return []dto.InventoryRow{
		{
			ImportRef: "loc-1", URL: "/location/1", Name: "Shelf", Location: []string{"Garage"},
		},
		{
			ImportRef: "it-1", ParentImportRef: "", URL: "/item/2", Location: []string{"Garage", "Shelf"},
			Tags: [][]string{{"Tools", "Power"}, {"Important"}}, AssetID: vo.AssetID(12), Name: "=cmd|' /C calc'!A0",
			Description: "18V drill", Notes: "-negative", Quantity: 2, Insured: true, Manufacturer: "Bosch",
			ModelNumber: "GSR", SerialNumber: "S/N 1", LifetimeWarranty: true, WarrantyExpires: vo.NewDateOnly(2027, 5, 1),
			PurchaseDate: vo.NewDateOnly(2024, 1, 2), PurchaseFrom: "@shop", PurchasePrice: 99.5,
			Fields: []dto.CSVField{{Name: "Voltage", Value: "18V"}},
		},
	}
}

func TestCSVRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	codec := reporting.CSVCodec{}
	if err := codec.Write(&buf, sampleRows()); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("export starts with a UTF-8 BOM")
	}
	// Ninguna celda del fichero empieza por un carácter de fórmula.
	r := csv.NewReader(bytes.NewReader(buf.Bytes()[3:]))
	recs, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range recs {
		for _, cell := range rec {
			if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
				t.Fatalf("formula injection in exported cell %q", cell)
			}
		}
	}
	rows, err := codec.Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	want := sampleRows()
	for i := range want {
		rows[i].Line = 0
		if rows[i].Fields == nil {
			rows[i].Fields = want[i].Fields
		}
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("round trip:\n got %+v\nwant %+v", rows, want)
	}
}

func TestCSVReadErrors(t *testing.T) {
	cases := map[string]string{
		"empty":            "",
		"no name column":   "BH.description\nx\n",
		"missing name":     "BH.name,BH.quantity\n,1\n",
		"bad number":       "BH.name,BH.quantity\nx,abc\n",
		"negative price":   "BH.name,BH.purchase_price\nx,-5\n",
		"bad date":         "BH.name,BH.purchase_date\nx,31/12/2024\n",
		"bad bool":         "BH.name,BH.insured\nx,maybe\n",
		"bad asset":        "BH.name,BH.asset_id\nx,abc\n",
		"duplicate column": "BH.name,BH.name\nx,y\n",
		"broken quotes":    "BH.name\n\"x\n",
	}
	for name, in := range cases {
		_, err := reporting.CSVCodec{}.Read(strings.NewReader(in))
		if !errors.Is(err, domain.ErrValidation) {
			t.Errorf("%s: want validation error, got %v", name, err)
		}
	}
}

func TestCSVReadAcceptsForeignColumnsAndBlankLines(t *testing.T) {
	in := "Extra,BH.name,BH.asset_id,BH.field.Color\nignored,Lamp,#000-003,blue\n\n"
	rows, err := reporting.CSVCodec{}.Read(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Name != "Lamp" || rows[0].AssetID != 3 || rows[0].Fields[0] != (dto.CSVField{Name: "Color", Value: "blue"}) {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestBillOfMaterials(t *testing.T) {
	var buf bytes.Buffer
	err := reporting.CSVCodec{}.WriteBillOfMaterials(&buf, []dto.BOMRow{
		{AssetID: 1, Name: "+Drill", Location: []string{"Garage"}, Quantity: 2, UnitPrice: 10, TotalPrice: 20},
		{Name: "Lamp", Quantity: 1, UnitPrice: 5.5, TotalPrice: 5.5},
	})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "'+Drill") || !strings.Contains(out, "TOTAL,,,,,,25.5") {
		t.Fatalf("bill of materials:\n%s", out)
	}
}

// FuzzCSVRead: el importador nunca entra en pánico y solo devuelve errores
// de validación ante entradas arbitrarias.
func FuzzCSVRead(f *testing.F) {
	var buf bytes.Buffer
	_ = reporting.CSVCodec{}.Write(&buf, sampleRows())
	f.Add(buf.Bytes())
	f.Add([]byte("BH.name,BH.location,BH.tags\nx,a/b\\/c,t1;t2\\;x\n"))
	f.Add([]byte("BH.name\n\"unterminated"))
	f.Fuzz(func(t *testing.T, data []byte) {
		rows, err := reporting.CSVCodec{}.Read(bytes.NewReader(data))
		if err != nil {
			if !errors.Is(err, domain.ErrValidation) {
				t.Fatalf("non-validation error: %v", err)
			}
			return
		}
		for _, r := range rows {
			if r.Name == "" || len(r.Location) > dto.MaxCSVPathDepth {
				t.Fatalf("invalid row accepted: %+v", r)
			}
		}
	})
}
