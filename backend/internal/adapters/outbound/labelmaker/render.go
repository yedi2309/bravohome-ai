package labelmaker

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"

	"codeberg.org/go-pdf/fpdf"
	"golang.org/x/image/draw"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
)

// Límites de salida (OWASP API4): una etiqueta y un PNG compuesto.
const (
	MaxLabelSide    = 16384
	MaxOutputPixels = 64 << 20
	mmPerInch       = 25.4
	cssDPI          = 96.0
)

// Options configura el renderizador.
type Options struct {
	// RegularFontPath y BoldFontPath (BRAVOHOME_LABEL_MAKER_*_FONT_PATH)
	// sustituyen a las fuentes Go embebidas.
	RegularFontPath string
	BoldFontPath    string
}

// Renderer implementa out.LabelRenderer.
type Renderer struct {
	fonts *fonts
}

var _ out.LabelRenderer = (*Renderer)(nil)

// NewRenderer carga las fuentes.
func NewRenderer(o Options) (*Renderer, error) {
	var reg, bold []byte
	var err error
	if o.RegularFontPath != "" {
		if reg, err = os.ReadFile(o.RegularFontPath); err != nil {
			return nil, fmt.Errorf("labelmaker: read regular font: %w", err)
		}
	}
	if o.BoldFontPath != "" {
		if bold, err = os.ReadFile(o.BoldFontPath); err != nil {
			return nil, fmt.Errorf("labelmaker: read bold font: %w", err)
		}
	}
	f, err := newFonts(reg, bold)
	if err != nil {
		return nil, err
	}
	return &Renderer{fonts: f}, nil
}

// Validate comprueba el documento Fabric.
func (r *Renderer) Validate(canvasData []byte) error {
	_, err := parseCanvas(canvasData)
	return err
}

// pixels convierte mm a píxeles del DPI dado.
func pixels(mm float64, dpi int) int {
	return int(math.Round(mm / mmPerInch * float64(dpi)))
}

// labelSize devuelve el tamaño en píxeles de una etiqueta y comprueba los
// límites de memoria.
func labelSize(t labeling.LabelTemplate) (int, int, error) {
	w, h := pixels(t.Width, t.DPI), pixels(t.Height, t.DPI)
	if w < 1 || h < 1 || w > MaxLabelSide || h > MaxLabelSide || w*h > MaxOutputPixels {
		return 0, 0, domain.NewValidation("dpi", "label size at this DPI exceeds the render limits")
	}
	return w, h, nil
}

// Render dibuja una etiqueta por cada elemento de data y las maqueta.
func (r *Renderer) Render(ctx context.Context, t labeling.LabelTemplate, data []out.LabelData, opts out.RenderOptions) (dto.RenderedLabel, error) {
	if len(data) == 0 {
		return dto.RenderedLabel{}, domain.NewValidation("items", "must not be empty")
	}
	c, err := parseCanvas(t.CanvasData)
	if err != nil {
		return dto.RenderedLabel{}, err
	}
	w, h, err := labelSize(t)
	if err != nil {
		return dto.RenderedLabel{}, err
	}
	format := opts.Format
	if format == "" {
		format = t.OutputFormat
	}
	if format == labeling.FormatPNG && len(data)*w*h > MaxOutputPixels {
		return dto.RenderedLabel{}, domain.NewValidation("format", "too many labels for a single PNG; use pdf")
	}
	labels := make([]*image.RGBA, len(data))
	for i, d := range data {
		if err := ctx.Err(); err != nil {
			return dto.RenderedLabel{}, err
		}
		if labels[i], err = r.drawLabel(c, d.Values, w, h, float64(t.DPI)/cssDPI); err != nil {
			return dto.RenderedLabel{}, err
		}
	}
	if format == labeling.FormatPNG {
		return encodePNGStrip(labels)
	}
	return r.pdf(ctx, t, labels, opts)
}

// drawLabel dibuja una etiqueta de w x h píxeles; k es el factor entre
// píxeles CSS del lienzo y píxeles de salida.
func (r *Renderer) drawLabel(c *canvas, values map[labeling.Placeholder]string, w, h int, k float64) (*image.RGBA, error) {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(c.background), image.Point{}, draw.Src)
	for i := range c.objects {
		o := c.objects[i] // copia: drawText ajusta campos
		sw := 0.0
		if o.stroke != nil && o.kind != kindText {
			sw = o.strokeWidth
		}
		bw := (o.width + sw) * o.scaleX * k
		bh := (o.height + sw) * o.scaleY * k
		if bw < 0.5 || bh < 0.5 {
			continue
		}
		iw, ih := int(math.Ceil(bw)), int(math.Ceil(bh))
		if iw > MaxLabelSide || ih > MaxLabelSide || iw*ih > MaxOutputPixels {
			return nil, domain.NewValidation("canvasData", "an object is too large to render")
		}
		sub := image.NewRGBA(image.Rect(0, 0, iw, ih))
		switch o.kind {
		case kindText:
			text := labeling.RenderText(o.text, values)
			if err := r.fonts.drawText(sub, &o, text, o.fontSize*o.scaleY*k); err != nil {
				return nil, err
			}
		case kindRect:
			drawRect(sub, o.fill, o.stroke, sw*o.scaleX*k, o.rx*o.scaleX*k)
		case kindLine:
			cx, cy := bw/2, bh/2
			sx, sy := o.scaleX*k, o.scaleY*k
			drawLine(sub, *o.stroke, o.strokeWidth*math.Min(sx, sy), cx+o.x1*sx, cy+o.y1*sy, cx+o.x2*sx, cy+o.y2*sy)
		case kindImage:
			draw.BiLinear.Scale(sub, sub.Bounds(), o.img, o.img.Bounds(), draw.Over, nil)
		case kindBarcode:
			drawBarcode(sub, o.format, labeling.RenderText(o.data, values))
		}
		compose(dst, sub, o.left*k, o.top*k, o.originX*bw, o.originY*bh, o.angle, o.opacity)
	}
	return dst, nil
}

// encodePNGStrip codifica una etiqueta o, si hay varias, una tira vertical
// con 8 px de separación (impresoras de rollo continuo).
func encodePNGStrip(labels []*image.RGBA) (dto.RenderedLabel, error) {
	img := labels[0]
	if len(labels) > 1 {
		const gap = 8
		lw, lh := labels[0].Bounds().Dx(), labels[0].Bounds().Dy()
		img = image.NewRGBA(image.Rect(0, 0, lw, len(labels)*(lh+gap)-gap))
		draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
		for i, l := range labels {
			draw.Draw(img, l.Bounds().Add(image.Pt(0, i*(lh+gap))), l, image.Point{}, draw.Src)
		}
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
		return dto.RenderedLabel{}, err
	}
	return dto.RenderedLabel{MimeType: "image/png", Data: buf.Bytes()}, nil
}

// grid es la maquetación efectiva de una hoja (mm).
type grid struct {
	pageW, pageH     float64
	cols, rows       int
	marginT, marginL float64
	gutterX, gutterY float64
	sheet            bool
}

// Márgenes de la maquetación automática en Letter/A4 sin hoja definida.
const (
	autoMargin = 10.0
	autoGutter = 2.0
)

// layout decide la hoja: la de la plantilla, una automática en Letter/A4 o
// una página por etiqueta del tamaño de la etiqueta.
func layout(t labeling.LabelTemplate, opts out.RenderOptions) (grid, error) {
	if s := t.SheetLayout; s != nil {
		sl := *s
		if opts.PageSize == labeling.PageLetter || opts.PageSize == labeling.PageA4 {
			sl.PageSize = opts.PageSize
		}
		pw, ph := sl.Dimensions()
		return grid{pw, ph, sl.Columns, sl.Rows, sl.MarginTop, sl.MarginLeft, sl.GutterX, sl.GutterY, true}, nil
	}
	if opts.PageSize == labeling.PageLetter || opts.PageSize == labeling.PageA4 {
		pw, ph := (&labeling.SheetLayout{PageSize: opts.PageSize}).Dimensions()
		cols := int((pw - 2*autoMargin + autoGutter) / (t.Width + autoGutter))
		rows := int((ph - 2*autoMargin + autoGutter) / (t.Height + autoGutter))
		if cols < 1 || rows < 1 {
			return grid{}, domain.NewValidation("pageSize", "the label does not fit on the page")
		}
		return grid{pw, ph, cols, rows, autoMargin, autoMargin, autoGutter, autoGutter, true}, nil
	}
	return grid{pageW: t.Width, pageH: t.Height, cols: 1, rows: 1}, nil
}

// pdf maqueta las etiquetas en hojas. SkipLabels deja libres las primeras
// posiciones de la primera hoja (hojas de pegatinas ya empezadas) y los
// offsets de la plantilla corrigen el desfase de la impresora.
func (r *Renderer) pdf(ctx context.Context, t labeling.LabelTemplate, labels []*image.RGBA, opts out.RenderOptions) (dto.RenderedLabel, error) {
	g, err := layout(t, opts)
	if err != nil {
		return dto.RenderedLabel{}, err
	}
	skip := 0
	if g.sheet {
		skip = opts.SkipLabels
	}
	per := g.cols * g.rows
	size := fpdf.SizeType{Wd: g.pageW, Ht: g.pageH}
	doc := fpdf.NewCustom(&fpdf.InitType{OrientationStr: "P", UnitStr: "mm", Size: size})
	doc.SetCreator("BravoHome", true)
	doc.SetAutoPageBreak(false, 0)
	doc.SetMargins(0, 0, 0)
	cutGuide := opts.ShowCutGuide || (t.SheetLayout != nil && t.SheetLayout.ShowCutGuide)
	for i, l := range labels {
		if err := ctx.Err(); err != nil {
			return dto.RenderedLabel{}, err
		}
		pos := i + skip
		if pos%per == 0 || i == 0 {
			doc.AddPageFormat("P", size)
		}
		slot := pos % per
		col, row := slot%g.cols, slot/g.cols
		x := g.marginL + float64(col)*(t.Width+g.gutterX) + t.OffsetX
		y := g.marginT + float64(row)*(t.Height+g.gutterY) + t.OffsetY
		var buf bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, l); err != nil {
			return dto.RenderedLabel{}, err
		}
		name := fmt.Sprintf("label-%d", i)
		opt := fpdf.ImageOptions{ImageType: "PNG"}
		doc.RegisterImageOptionsReader(name, opt, &buf)
		doc.ImageOptions(name, x, y, t.Width, t.Height, false, opt, 0, "")
		if cutGuide {
			doc.SetDrawColor(180, 180, 180)
			doc.SetLineWidth(0.1)
			doc.Rect(x, y, t.Width, t.Height, "D")
		}
	}
	var out bytes.Buffer
	if err := doc.Output(&out); err != nil {
		return dto.RenderedLabel{}, fmt.Errorf("labelmaker: pdf: %w", err)
	}
	return dto.RenderedLabel{MimeType: "application/pdf", Data: out.Bytes()}, nil
}

// Paleta del logo del QR.
var (
	brandColor = color.RGBA{0x1f, 0x6f, 0xeb, 0xff}
	white      = color.RGBA{255, 255, 255, 255}
)
