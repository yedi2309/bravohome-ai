package labelmaker

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"sync"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/datamatrix"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/qr"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/f64"
	"golang.org/x/image/math/fixed"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
)

// fonts guarda las fuentes regular y negrita, y caché de caras por tamaño.
type fonts struct {
	regular, bold *opentype.Font
	mu            sync.Mutex
	faces         map[faceKey]font.Face
}

type faceKey struct {
	bold bool
	size float64
}

// maxCachedFaces acota la caché (el autoajuste prueba muchos tamaños).
const maxCachedFaces = 256

// newFonts carga las fuentes TTF/OTF indicadas o, si están vacías, las
// fuentes Go embebidas.
func newFonts(regular, bold []byte) (*fonts, error) {
	if regular == nil {
		regular = goregular.TTF
	}
	if bold == nil {
		bold = gobold.TTF
	}
	r, err := opentype.Parse(regular)
	if err != nil {
		return nil, fmt.Errorf("labelmaker: regular font: %w", err)
	}
	b, err := opentype.Parse(bold)
	if err != nil {
		return nil, fmt.Errorf("labelmaker: bold font: %w", err)
	}
	return &fonts{regular: r, bold: b, faces: make(map[faceKey]font.Face)}, nil
}

// face devuelve una cara de size píxeles (a 72 DPI, punto = píxel).
func (f *fonts) face(bold bool, size float64) (font.Face, error) {
	size = math.Round(size*4) / 4
	k := faceKey{bold, size}
	f.mu.Lock()
	defer f.mu.Unlock()
	if fc, ok := f.faces[k]; ok {
		return fc, nil
	}
	src := f.regular
	if bold {
		src = f.bold
	}
	fc, err := opentype.NewFace(src, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, err
	}
	if len(f.faces) >= maxCachedFaces {
		clear(f.faces)
	}
	f.faces[k] = fc
	return fc, nil
}

// --- Texto -------------------------------------------------------------------

// layoutLines parte el texto en líneas; con wrap ajusta por palabras a
// maxW píxeles y corta las palabras que no caben.
func layoutLines(face font.Face, text string, wrap bool, maxW float64) []string {
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if !wrap {
			out = append(out, para)
			continue
		}
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		for _, w := range words {
			cand := w
			if line != "" {
				cand = line + " " + w
			}
			if width(face, cand) <= maxW {
				line = cand
				continue
			}
			if line != "" {
				out = append(out, line)
			}
			// Palabra más ancha que la caja: se corta por runas.
			for width(face, w) > maxW && len([]rune(w)) > 1 {
				rs := []rune(w)
				n := len(rs) - 1
				for n > 1 && width(face, string(rs[:n])) > maxW {
					n--
				}
				out = append(out, string(rs[:n]))
				w = string(rs[n:])
			}
			line = w
		}
		out = append(out, line)
	}
	return out
}

func width(face font.Face, s string) float64 {
	return float64(font.MeasureString(face, s)) / 64
}

// fits indica si el texto cabe en la caja con el tamaño dado.
func (f *fonts) fits(o *object, size, boxW, boxH float64) bool {
	face, err := f.face(o.bold, size)
	if err != nil {
		return false
	}
	lines := layoutLines(face, o.text, o.wrap, boxW)
	if float64(len(lines))*size*o.lineHeight > boxH+0.5 {
		return false
	}
	for _, l := range lines {
		if width(face, l) > boxW+0.5 {
			return false
		}
	}
	return true
}

// drawText dibuja el texto en dst (del tamaño de la caja). Con autoFit
// reduce el tamaño por búsqueda binaria hasta que el texto cabe.
func (f *fonts) drawText(dst *image.RGBA, o *object, text string, size float64) error {
	boxW, boxH := float64(dst.Bounds().Dx()), float64(dst.Bounds().Dy())
	o.text = text
	if o.autoFit && !f.fits(o, size, boxW, boxH) {
		lo, hi := 1.0, size
		for range 14 {
			mid := (lo + hi) / 2
			if f.fits(o, mid, boxW, boxH) {
				lo = mid
			} else {
				hi = mid
			}
		}
		size = lo
	}
	face, err := f.face(o.bold, size)
	if err != nil {
		return err
	}
	lines := layoutLines(face, text, o.wrap, boxW)
	ascent := float64(face.Metrics().Ascent) / 64
	descent := float64(face.Metrics().Descent) / 64
	lh := size * o.lineHeight
	// Fabric centra la caja de la fuente en cada línea.
	pad := (lh - (ascent + descent)) / 2
	d := &font.Drawer{Dst: dst, Src: image.NewUniform(*o.fill), Face: face}
	for i, l := range lines {
		x := 0.0
		switch o.align {
		case "center":
			x = (boxW - width(face, l)) / 2
		case "right", "end":
			x = boxW - width(face, l)
		}
		y := float64(i)*lh + pad + ascent
		if y-ascent > boxH {
			break
		}
		d.Dot = fixed.Point26_6{X: fixed.Int26_6(x * 64), Y: fixed.Int26_6(y * 64)}
		d.DrawString(l)
	}
	return nil
}

// --- Formas -------------------------------------------------------------------

// drawRect rellena y perfila un rectángulo (con esquinas redondeadas rx)
// que ocupa dst; sw es el grosor del trazo en píxeles.
func drawRect(dst *image.RGBA, fill, stroke *color.RGBA, sw, rx float64) {
	b := dst.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	rx = math.Min(rx, math.Min(w, h)/2)
	inside := func(x, y, inset float64) bool {
		x0, y0, x1, y1 := inset, inset, w-inset, h-inset
		if x < x0 || y < y0 || x > x1 || y > y1 {
			return false
		}
		r := math.Max(rx-inset, 0)
		cx := math.Max(x0+r-x, math.Max(x-(x1-r), 0))
		cy := math.Max(y0+r-y, math.Max(y-(y1-r), 0))
		return cx*cx+cy*cy <= r*r || r == 0
	}
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			x, y := float64(px-b.Min.X)+0.5, float64(py-b.Min.Y)+0.5
			if !inside(x, y, 0) {
				continue
			}
			switch {
			case stroke != nil && sw > 0 && !inside(x, y, sw):
				blend(dst, px, py, *stroke)
			case fill != nil:
				blend(dst, px, py, *fill)
			}
		}
	}
}

// drawLine dibuja un segmento de grosor sw entre (x1,y1) y (x2,y2).
func drawLine(dst *image.RGBA, c color.RGBA, sw, x1, y1, x2, y2 float64) {
	b := dst.Bounds()
	r := math.Max(sw/2, 0.5)
	dx, dy := x2-x1, y2-y1
	l2 := dx*dx + dy*dy
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			x, y := float64(px-b.Min.X)+0.5, float64(py-b.Min.Y)+0.5
			t := 0.0
			if l2 > 0 {
				t = math.Max(0, math.Min(1, ((x-x1)*dx+(y-y1)*dy)/l2))
			}
			ex, ey := x1+t*dx-x, y1+t*dy-y
			if ex*ex+ey*ey <= r*r {
				blend(dst, px, py, c)
			}
		}
	}
}

// blend compone c (premultiplicado) sobre el píxel.
func blend(dst *image.RGBA, x, y int, c color.RGBA) {
	if c.A == 255 {
		dst.SetRGBA(x, y, c)
		return
	}
	o := dst.RGBAAt(x, y)
	a := 255 - uint32(c.A)
	mix := func(s, d uint8) uint8 { return clamp8(uint32(s) + uint32(d)*a/255) }
	dst.SetRGBA(x, y, color.RGBA{R: mix(c.R, o.R), G: mix(c.G, o.G), B: mix(c.B, o.B), A: mix(c.A, o.A)})
}

// clamp8 satura v a un byte.
func clamp8(v uint32) uint8 {
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// --- Códigos de barras ---------------------------------------------------------

// encodeBarcode codifica data en el formato f. UPC-A se codifica como
// EAN-13 con un 0 inicial (son equivalentes).
func encodeBarcode(f labeling.BarcodeFormat, data string) (barcode.Barcode, error) {
	if err := labeling.CheckBarcodeContent(f, data); err != nil {
		return nil, err
	}
	switch f {
	case "qr":
		return qr.Encode(data, qr.M, qr.Auto)
	case "datamatrix":
		return datamatrix.Encode(data)
	case "code128":
		return code128.Encode(data)
	case "code39":
		return code39.Encode(strings.ToUpper(data), false, false)
	case "ean13", "ean8":
		return ean.Encode(data)
	case "upca":
		return ean.Encode("0" + data)
	}
	return nil, fmt.Errorf("labelmaker: unsupported barcode format %q", f)
}

// is2D indica si el formato es matricial (se dibuja cuadrado).
func is2D(f labeling.BarcodeFormat) bool { return f == "qr" || f == "datamatrix" }

// drawBarcode dibuja el código en dst con módulos de un número entero de
// píxeles siempre que quepan (lectura fiable en impresoras térmicas). Si
// el contenido no se puede codificar (p. ej. un placeholder vacío en un
// EAN-13), dibuja un recuadro gris para que se vea en la vista previa.
func drawBarcode(dst *image.RGBA, f labeling.BarcodeFormat, data string) {
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	bc, err := encodeBarcode(f, data)
	if err != nil {
		drawRect(dst, nil, &color.RGBA{160, 160, 160, 255}, 1, 0)
		return
	}
	mw, mh := bc.Bounds().Dx(), bc.Bounds().Dy()
	var tw, th int
	if is2D(f) {
		side := min(w, h)
		if m := side / mw; m >= 1 {
			side = m * mw
		}
		tw, th = side, side
	} else {
		tw, th = w, h
		if m := w / mw; m >= 1 {
			tw = m * mw
		}
		_ = mh
	}
	if tw < 1 || th < 1 {
		return
	}
	scaled, err := barcode.Scale(bc, tw, th)
	if err != nil {
		return
	}
	off := image.Pt(b.Min.X+(w-tw)/2, b.Min.Y+(h-th)/2)
	draw.Draw(dst, image.Rectangle{off, off.Add(image.Pt(tw, th))}, scaled, scaled.Bounds().Min, draw.Over)
}

// --- Composición ---------------------------------------------------------------

// compose coloca src (dibujado sin rotar) en dst: el punto de origen (ox,
// oy) de src cae en (x, y) y se rota angle grados alrededor de él, como en
// Fabric.js.
func compose(dst *image.RGBA, src *image.RGBA, x, y, ox, oy, angle, opacity float64) {
	var mask image.Image
	if opacity < 1 {
		mask = image.NewUniform(color.Alpha{uint8(math.Round(opacity * 255))})
	}
	norm := math.Mod(angle+360, 360)
	if norm == 0 {
		p := image.Pt(int(math.Round(x-ox)), int(math.Round(y-oy)))
		r := src.Bounds().Sub(src.Bounds().Min).Add(p)
		draw.DrawMask(dst, r, src, src.Bounds().Min, mask, image.Point{}, draw.Over)
		return
	}
	rad := angle * math.Pi / 180
	sin, cos := math.Sincos(rad)
	a, bb, d, e := cos, -sin, sin, cos
	m := f64.Aff3{a, bb, x - (a*ox + bb*oy), d, e, y - (d*ox + e*oy)}
	var interp draw.Transformer = draw.BiLinear
	if math.Mod(norm, 90) == 0 {
		interp = draw.NearestNeighbor // códigos nítidos a 90/180/270
	}
	opts := &draw.Options{}
	if mask != nil {
		opts.SrcMask = mask
	}
	interp.Transform(dst, m, src, src.Bounds(), draw.Over, opts)
}
