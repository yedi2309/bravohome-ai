package labelmaker

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func newRenderer(t *testing.T) *Renderer {
	t.Helper()
	r, err := NewRenderer(Options{})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// template crea una plantilla de 50 x 25 mm a 96 DPI: 1 mm ≈ 3,78 px.
func template(canvas string) labeling.LabelTemplate {
	return labeling.LabelTemplate{
		ID: vo.NewID(), Name: "t", Width: 50.8, Height: 25.4, DPI: 96,
		OutputFormat: labeling.FormatPNG, CanvasData: []byte(canvas),
	}
}

func values(name string) []out.LabelData {
	return []out.LabelData{{Values: map[labeling.Placeholder]string{"name": name, "asset_id": "000-001"}}}
}

func decodePNG(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("not a PNG: %v", err)
	}
	return img
}

// dark cuenta los píxeles oscuros de r.
func dark(img image.Image, r image.Rectangle) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			if (cr+cg+cb)/3 < 0x8000 {
				n++
			}
		}
	}
	return n
}

func TestValidateRejectsUnsafeOrUnknownCanvas(t *testing.T) {
	r := newRenderer(t)
	many := `{"objects":[` + strings.Repeat(`{"type":"rect","width":1,"height":1},`, MaxObjects) + `{"type":"rect"}]}`
	cases := map[string]string{
		"not json":       `{"objects":`,
		"unknown type":   `{"objects":[{"type":"path"}]}`,
		"remote image":   `{"objects":[{"type":"image","src":"http://169.254.169.254/x.png"}]}`,
		"svg data image": `{"objects":[{"type":"image","src":"data:image/svg+xml;base64,PHN2Zz4="}]}`,
		"bad color":      `{"objects":[{"type":"rect","width":5,"height":5,"fill":"url(javascript:x)"}]}`,
		"nan coordinate": `{"objects":[{"type":"rect","left":1e309}]}`,
		"bad barcode":    `{"objects":[{"type":"barcode","format":"pdf417","data":"x"}]}`,
		"huge font":      `{"objects":[{"type":"textbox","text":"x","fontSize":5000}]}`,
		"too many":       many,
	}
	for name, canvas := range cases {
		t.Run(name, func(t *testing.T) {
			if err := r.Validate([]byte(canvas)); !errors.Is(err, domain.ErrValidation) {
				t.Fatalf("want validation error, got %v", err)
			}
		})
	}
	if err := r.Validate(nil); err != nil {
		t.Fatalf("empty canvas must be valid: %v", err)
	}
}

func TestRenderPNGDrawsTextAndShapes(t *testing.T) {
	// Arrange
	r := newRenderer(t)
	canvas := `{"version":"7.0.0","background":"#ffffff","objects":[
		{"type":"Textbox","left":4,"top":4,"width":180,"height":40,"text":"{{name}}","fontSize":24,"fontWeight":"bold","originX":"left","originY":"top"},
		{"type":"Rect","left":0,"top":80,"width":192,"height":16,"fill":"#000","originX":"left","originY":"top"},
		{"type":"Line","left":0,"top":60,"width":192,"height":0,"x1":-96,"y1":0,"x2":96,"y2":0,"stroke":"black","strokeWidth":2,"originX":"left","originY":"top"}
	]}`
	tmpl := template(canvas)

	// Act
	res, err := r.Render(context.Background(), tmpl, values("Taladro"), out.RenderOptions{Format: labeling.FormatPNG})
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	img := decodePNG(t, res.Data)
	if b := img.Bounds(); b.Dx() != 192 || b.Dy() != 96 {
		t.Fatalf("size = %v, want 192x96", b)
	}
	if dark(img, image.Rect(0, 0, 192, 50)) < 50 {
		t.Error("text was not drawn")
	}
	if n := dark(img, image.Rect(0, 82, 192, 94)); n < 192*10 {
		t.Errorf("rectangle not filled: %d dark px", n)
	}
	if dark(img, image.Rect(0, 59, 192, 62)) < 150 {
		t.Error("line not drawn")
	}
}

func TestRenderTextAutoFitShrinksToBox(t *testing.T) {
	r := newRenderer(t)
	long := strings.Repeat("Etiqueta muy larga ", 10)
	canvas := fmt.Sprintf(`{"objects":[{"type":"textbox","left":0,"top":0,"width":96,"height":20,"text":%q,"fontSize":30,"autoFit":true}]}`, long)
	res, err := r.Render(context.Background(), template(canvas), values("x"), out.RenderOptions{Format: labeling.FormatPNG})
	if err != nil {
		t.Fatal(err)
	}
	img := decodePNG(t, res.Data)
	if dark(img, image.Rect(0, 0, 96, 20)) == 0 {
		t.Fatal("autofit text not drawn")
	}
	if dark(img, image.Rect(0, 22, 192, 96)) != 0 {
		t.Fatal("autofit text overflows its box")
	}
}

func TestRenderAllBarcodeFormats(t *testing.T) {
	r := newRenderer(t)
	data := map[labeling.BarcodeFormat]string{
		"qr": "{{asset_id}}", "datamatrix": "BH-{{asset_id}}", "code128": "{{asset_id}}", "code39": "ABC-123",
		"ean13": "590123412345", "ean8": "9638507", "upca": "03600029145",
	}
	for _, f := range labeling.BarcodeFormats {
		t.Run(string(f), func(t *testing.T) {
			canvas := fmt.Sprintf(`{"objects":[{"type":"barcode","format":%q,"data":%q,"left":0,"top":0,"width":192,"height":96}]}`, f, data[f])
			res, err := r.Render(context.Background(), template(canvas), values("x"), out.RenderOptions{Format: labeling.FormatPNG})
			if err != nil {
				t.Fatal(err)
			}
			img := decodePNG(t, res.Data)
			if n := dark(img, img.Bounds()); n < 500 {
				t.Fatalf("barcode not drawn (%d dark px)", n)
			}
		})
	}
}

func TestRenderInvalidBarcodeContentDrawsPlaceholderBox(t *testing.T) {
	r := newRenderer(t)
	canvas := `{"objects":[{"type":"barcode","format":"ean13","data":"{{name}}","left":0,"top":0,"width":192,"height":96}]}`
	res, err := r.Render(context.Background(), template(canvas), values("not digits"), out.RenderOptions{Format: labeling.FormatPNG})
	if err != nil {
		t.Fatal(err)
	}
	img := decodePNG(t, res.Data)
	if dark(img, image.Rect(10, 10, 180, 85)) != 0 {
		t.Fatal("an invalid EAN must not render bars")
	}
}

func TestRenderRotationAndEmbeddedImage(t *testing.T) {
	r := newRenderer(t)
	src := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for i := range src.Pix {
		src.Pix[i] = 0
		if i%4 == 3 {
			src.Pix[i] = 255
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, src)
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	// Un rectángulo de 80x10 girado 90° alrededor de (100,0) ocupa x∈[90,100], y∈[0,80].
	canvas := fmt.Sprintf(`{"objects":[
		{"type":"rect","left":100,"top":0,"width":80,"height":10,"fill":"#000","angle":90},
		{"type":"image","left":0,"top":60,"width":10,"height":10,"scaleX":2,"scaleY":2,"src":%q}
	]}`, uri)
	res, err := r.Render(context.Background(), template(canvas), values("x"), out.RenderOptions{Format: labeling.FormatPNG})
	if err != nil {
		t.Fatal(err)
	}
	img := decodePNG(t, res.Data)
	if n := dark(img, image.Rect(91, 2, 99, 78)); n < 8*70 {
		t.Errorf("rotated rect misplaced: %d dark px", n)
	}
	if dark(img, image.Rect(100, 0, 192, 10)) != 0 {
		t.Error("unrotated position must stay empty")
	}
	if n := dark(img, image.Rect(0, 60, 20, 80)); n < 380 {
		t.Errorf("scaled image not drawn: %d", n)
	}
}

func pdfPages(data []byte) int {
	return bytes.Count(data, []byte("/Type /Page\n")) + bytes.Count(data, []byte("/Type /Page ")) + bytes.Count(data, []byte("/Type /Page>"))
}

func TestRenderPDFSheetLayout(t *testing.T) {
	r := newRenderer(t)
	p, _ := labeling.FindPreset("avery-l7160") // 21 por hoja A4
	tmpl := template(`{"objects":[{"type":"textbox","text":"{{asset_id}}","width":100,"height":30}]}`)
	tmpl.Width, tmpl.Height, tmpl.SheetLayout = p.Width, p.Height, p.Sheet
	data := make([]out.LabelData, 30)
	for i := range data {
		data[i] = out.LabelData{Values: map[labeling.Placeholder]string{"asset_id": vo.AssetID(i + 1).String()}}
	}

	res, err := r.Render(context.Background(), tmpl, data, out.RenderOptions{Format: labeling.FormatPDF, ShowCutGuide: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.MimeType != "application/pdf" || !bytes.HasPrefix(res.Data, []byte("%PDF-")) {
		t.Fatal("not a PDF")
	}
	if n := pdfPages(res.Data); n != 2 {
		t.Fatalf("pages = %d, want 2 (30 labels, 21 per sheet)", n)
	}

	// Saltar 20 posiciones deja 1 en la primera hoja y 1 en la segunda.
	res, err = r.Render(context.Background(), tmpl, data[:2], out.RenderOptions{Format: labeling.FormatPDF, SkipLabels: 20})
	if err != nil {
		t.Fatal(err)
	}
	if n := pdfPages(res.Data); n != 2 {
		t.Fatalf("pages with skip = %d, want 2", n)
	}
}

func TestRenderPDFWithoutSheetIsOnePagePerLabelOrAutoGrid(t *testing.T) {
	r := newRenderer(t)
	tmpl := template(`{"objects":[]}`)
	data := []out.LabelData{{}, {}, {}}
	res, err := r.Render(context.Background(), tmpl, data, out.RenderOptions{Format: labeling.FormatPDF})
	if err != nil {
		t.Fatal(err)
	}
	if n := pdfPages(res.Data); n != 3 {
		t.Fatalf("pages = %d, want 3", n)
	}
	res, err = r.Render(context.Background(), tmpl, data, out.RenderOptions{Format: labeling.FormatPDF, PageSize: labeling.PageA4})
	if err != nil {
		t.Fatal(err)
	}
	if n := pdfPages(res.Data); n != 1 {
		t.Fatalf("auto grid pages = %d, want 1", n)
	}
}

func TestRenderLimits(t *testing.T) {
	r := newRenderer(t)
	tmpl := template(`{}`)
	tmpl.Width, tmpl.Height, tmpl.DPI = 1000, 1000, 1200 // 47.244 px por lado
	if _, err := r.Render(context.Background(), tmpl, values("x"), out.RenderOptions{Format: labeling.FormatPNG}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("oversized label: %v", err)
	}
	tmpl = template(`{}`)
	tmpl.Width, tmpl.Height, tmpl.DPI = 200, 200, 600 // 22 Mpx por etiqueta
	data := make([]out.LabelData, 4)
	if _, err := r.Render(context.Background(), tmpl, data, out.RenderOptions{Format: labeling.FormatPNG}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("oversized PNG strip: %v", err)
	}
}

func TestRenderPNGStripStacksLabels(t *testing.T) {
	r := newRenderer(t)
	res, err := r.Render(context.Background(), template(`{}`), []out.LabelData{{}, {}}, out.RenderOptions{Format: labeling.FormatPNG})
	if err != nil {
		t.Fatal(err)
	}
	if b := decodePNG(t, res.Data).Bounds(); b.Dx() != 192 || b.Dy() != 96*2+8 {
		t.Fatalf("strip size = %v", b)
	}
}

func TestQRCodeIsJPEGWithLogo(t *testing.T) {
	r := newRenderer(t)
	res, err := r.QRCode("https://bravohome.example/a/000-001")
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(res.Data))
	if err != nil || res.MimeType != "image/jpeg" {
		t.Fatalf("not a JPEG: %v", err)
	}
	// El centro contiene el mosaico azul y la casa blanca.
	b := img.Bounds()
	var blue, whiteN int
	d := b.Dx() / 14
	for y := b.Dy()/2 - d; y < b.Dy()/2+d; y++ {
		for x := b.Dx()/2 - d; x < b.Dx()/2+d; x++ {
			cr, _, cb, _ := img.At(x, y).RGBA()
			switch {
			case cb > 0xc000 && cr < 0x6000:
				blue++
			case cr > 0xe000 && cb > 0xe000:
				whiteN++
			}
		}
	}
	if blue < d*d/2 || whiteN < d*d/4 {
		t.Errorf("logo not drawn in the centre: blue=%d white=%d", blue, whiteN)
	}
	if _, err := r.QRCode(strings.Repeat("x", labeling.MaxQRBytes+1)); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("oversized data: %v", err)
	}
}

func TestParseColor(t *testing.T) {
	cases := map[string]*color.RGBA{
		"#000":                {R: 0, G: 0, B: 0, A: 255},
		"#FF0000":             {R: 255, G: 0, B: 0, A: 255},
		"rgb(0, 128, 255)":    {R: 0, G: 128, B: 255, A: 255},
		"rgba(255,255,255,0)": {R: 0, G: 0, B: 0, A: 0},
		"transparent":         nil,
	}
	for in, want := range cases {
		got, ok := parseColor(in)
		if !ok || (want == nil) != (got == nil) || (want != nil && *got != *want) {
			t.Errorf("parseColor(%q) = %v, %v", in, got, ok)
		}
	}
	for _, bad := range []string{"#12", "rgb(300,0,0)", "javascript:alert(1)", "#gggggg"} {
		if _, ok := parseColor(bad); ok {
			t.Errorf("parseColor(%q) accepted", bad)
		}
	}
}

func TestSplitCommand(t *testing.T) {
	cases := map[string][]string{
		`lp -d "Brother QL" {{.FileName}}`:    {"lp", "-d", "Brother QL", "{{.FileName}}"},
		`print 'a b' c\ d`:                    {"print", "a b", "c d"},
		`cmd "x\"y" | rm -rf /`:               {"cmd", `x"y`, "|", "rm", "-rf", "/"},
		`  lpr   `:                            {"lpr"},
		`C:\Tools\print.exe "C:\My Labels\x"`: {`C:\Tools\print.exe`, `C:\My Labels\x`},
	}
	for in, want := range cases {
		got, err := SplitCommand(in)
		if err != nil || strings.Join(got, "\x00") != strings.Join(want, "\x00") {
			t.Errorf("SplitCommand(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{`lp "open`, `lp 'x`, "", "   "} {
		if _, err := SplitCommand(bad); err == nil {
			t.Errorf("SplitCommand(%q) accepted", bad)
		}
	}
}

func TestNewCommandPrinterRejectsShells(t *testing.T) {
	for _, c := range []string{"sh -c 'lp x'", "/bin/bash -c x", `C:\Windows\System32\cmd.exe /c x`, "powershell -Command x", "env sh"} {
		if _, err := NewCommandPrinter(c, 0); !errors.Is(err, ErrShellCommand) {
			t.Errorf("%q: want ErrShellCommand, got %v", c, err)
		}
	}
	p, err := NewCommandPrinter("", 0)
	if err != nil || p.Enabled() {
		t.Fatal("empty command must yield a disabled printer")
	}
}

// TestHelperPrinter es el "comando de impresión" de los tests: registra en
// BH_PRINT_LOG el contenido del fichero recibido y sus argumentos.
func TestHelperPrinter(t *testing.T) {
	log := os.Getenv("BH_PRINT_LOG")
	if log == "" {
		t.Skip("helper process")
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		os.Exit(3)
	}
	f, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	_, _ = fmt.Fprintf(f, "%s|%s\n", data, strings.Join(args[1:], ","))
	_ = f.Close()
	if os.Getenv("BH_PRINT_FAIL") != "" {
		os.Exit(1)
	}
	os.Exit(0)
}

func helperCommand(extra string) string {
	return fmt.Sprintf("%q -test.run=^TestHelperPrinter$ -- {{.FileName}} %s", os.Args[0], extra)
}

func TestCommandPrinterRunsWithoutShell(t *testing.T) {
	log := filepath.Join(t.TempDir(), "print.log")
	t.Setenv("BH_PRINT_LOG", log)

	// Con {{.Copies}}: una sola ejecución con el número de copias.
	p, err := NewCommandPrinter(helperCommand("{{.Copies}} ;rm"), 0)
	if err != nil {
		t.Fatal(err)
	}
	p.TempDir = t.TempDir()
	if err := p.Print(context.Background(), []byte("LABEL"), 3); err != nil {
		t.Fatal(err)
	}
	// Sin {{.Copies}}: una ejecución por copia.
	p2, _ := NewCommandPrinter(helperCommand(""), 0)
	p2.TempDir = p.TempDir
	if err := p2.Print(context.Background(), []byte("TWO"), 2); err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(log)
	want := "LABEL|3,;rm\nTWO|\nTWO|\n"
	if string(got) != want {
		t.Fatalf("log = %q, want %q", got, want)
	}
	if left, _ := os.ReadDir(p.TempDir); len(left) != 0 {
		t.Fatal("temporary label files must be removed")
	}

	t.Setenv("BH_PRINT_FAIL", "1")
	if err := p2.Print(context.Background(), []byte("X"), 1); err == nil {
		t.Fatal("a failing command must return an error")
	}
}

func FuzzParseCanvas(f *testing.F) {
	f.Add([]byte(`{"objects":[{"type":"textbox","text":"{{name}}","width":10,"height":10,"fill":"rgba(1,2,3,0.5)"}]}`))
	f.Add([]byte(`{"objects":[{"type":"barcode","format":"qr","data":"x","angle":45,"originX":"center"}]}`))
	f.Add([]byte(`{"objects":[{"type":"line","x1":-5,"y1":0,"x2":5,"y2":3,"stroke":"#abc"}]}`))
	f.Add([]byte(`{"background":"#fff0","objects":[{"type":"image","src":"data:image/png;base64,AAAA"}]}`))
	r, err := NewRenderer(Options{})
	if err != nil {
		f.Fatal(err)
	}
	tmpl := labeling.LabelTemplate{Width: 20, Height: 10, DPI: 72}
	f.Fuzz(func(t *testing.T, data []byte) {
		if err := r.Validate(data); err != nil {
			return
		}
		tmpl.CanvasData = data
		// Un lienzo válido debe dibujarse sin pánico.
		_, _ = r.Render(context.Background(), tmpl, []out.LabelData{{}}, out.RenderOptions{Format: labeling.FormatPNG})
	})
}
