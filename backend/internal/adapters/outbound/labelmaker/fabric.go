// Package labelmaker implementa out.LabelRenderer y out.LabelPrinter:
// dibuja el subconjunto de Fabric.js v7 que produce el editor de etiquetas
// (texto, rectángulos, líneas, imágenes embebidas y códigos de barras) a PNG
// o PDF, y envía etiquetas al comando de impresión sin intérprete de shell.
//
// Las coordenadas del lienzo están en píxeles CSS (96 DPI), como en el
// editor; el render las escala al DPI de la plantilla.
package labelmaker

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // decodificador de imágenes embebidas
	_ "image/jpeg"
	_ "image/png"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
)

// Límites del documento Fabric (OWASP API4).
const (
	MaxObjects        = 500
	MaxTextRunes      = 4000
	MaxCoordinate     = 100000.0
	MaxFontSize       = 400.0
	MaxEmbeddedPixels = 4096 // por lado de una imagen embebida
)

// Tipos de objeto admitidos (en minúsculas, Fabric v7 serializa "Textbox").
const (
	kindText    = "text"
	kindRect    = "rect"
	kindLine    = "line"
	kindImage   = "image"
	kindBarcode = "barcode"
)

var objectKinds = map[string]string{
	"text": kindText, "textbox": kindText, "i-text": kindText, "itext": kindText,
	"rect": kindRect, "line": kindLine, "image": kindImage, "barcode": kindBarcode,
}

// fabricDoc es el JSON de canvas.toJSON().
type fabricDoc struct {
	Version         string          `json:"version"`
	Objects         []fabricObject  `json:"objects"`
	Background      json.RawMessage `json:"background"`
	BackgroundColor json.RawMessage `json:"backgroundColor"`
}

// fabricObject reúne las propiedades que usa el renderizador. Las demás
// propiedades de Fabric se ignoran.
type fabricObject struct {
	Type        string          `json:"type"`
	Left        float64         `json:"left"`
	Top         float64         `json:"top"`
	Width       float64         `json:"width"`
	Height      float64         `json:"height"`
	ScaleX      *float64        `json:"scaleX"`
	ScaleY      *float64        `json:"scaleY"`
	Angle       float64         `json:"angle"`
	OriginX     json.RawMessage `json:"originX"`
	OriginY     json.RawMessage `json:"originY"`
	Fill        json.RawMessage `json:"fill"`
	Stroke      json.RawMessage `json:"stroke"`
	StrokeWidth float64         `json:"strokeWidth"`
	Opacity     *float64        `json:"opacity"`
	Visible     *bool           `json:"visible"`

	Text       string          `json:"text"`
	FontSize   float64         `json:"fontSize"`
	FontWeight json.RawMessage `json:"fontWeight"`
	TextAlign  string          `json:"textAlign"`
	LineHeight float64         `json:"lineHeight"`
	WordWrap   *bool           `json:"wordWrap"`
	AutoFit    bool            `json:"autoFit"`

	Rx float64 `json:"rx"`

	X1 float64 `json:"x1"`
	Y1 float64 `json:"y1"`
	X2 float64 `json:"x2"`
	Y2 float64 `json:"y2"`

	Src string `json:"src"`

	Format string `json:"format"`
	Data   string `json:"data"`
}

// object es un objeto ya validado y normalizado.
type object struct {
	kind             string
	left, top        float64
	width, height    float64
	scaleX, scaleY   float64
	angle            float64
	originX, originY float64 // 0, 0.5 o 1
	fill             *color.RGBA
	stroke           *color.RGBA
	strokeWidth      float64
	opacity          float64

	text       string
	fontSize   float64
	bold       bool
	align      string
	lineHeight float64
	wrap       bool
	autoFit    bool

	rx float64

	x1, y1, x2, y2 float64

	img image.Image

	format labeling.BarcodeFormat
	data   string
}

// canvas es un documento listo para dibujar.
type canvas struct {
	background color.RGBA
	objects    []object
}

// parseCanvas valida y normaliza el JSON. Un documento vacío es un lienzo en
// blanco.
func parseCanvas(raw []byte) (*canvas, error) {
	c := &canvas{background: color.RGBA{255, 255, 255, 255}}
	if len(bytes.TrimSpace(raw)) == 0 {
		return c, nil
	}
	if len(raw) > labeling.MaxCanvasBytes {
		return nil, domain.NewValidation("canvasData", "exceeds 4 MiB")
	}
	var doc fabricDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, domain.NewValidation("canvasData", "must be a Fabric.js JSON object")
	}
	if len(doc.Objects) > MaxObjects {
		return nil, domain.NewValidation("canvasData", "has too many objects")
	}
	for _, bg := range []json.RawMessage{doc.BackgroundColor, doc.Background} {
		if col, ok := colorField(bg); ok && col != nil {
			c.background = *col
		}
	}
	c.objects = make([]object, 0, len(doc.Objects))
	for i := range doc.Objects {
		o, skip, err := normalize(&doc.Objects[i])
		if err != nil {
			return nil, domain.NewValidation(fmt.Sprintf("canvasData.objects[%d]", i), err.Error())
		}
		if !skip {
			c.objects = append(c.objects, o)
		}
	}
	return c, nil
}

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > MaxCoordinate {
			return false
		}
	}
	return true
}

func normalize(f *fabricObject) (o object, skip bool, err error) {
	kind, ok := objectKinds[strings.ToLower(f.Type)]
	if !ok {
		return o, false, fmt.Errorf("unsupported object type %q", truncate(f.Type, 32))
	}
	if f.Visible != nil && !*f.Visible {
		return o, true, nil
	}
	o = object{
		kind: kind, left: f.Left, top: f.Top, width: f.Width, height: f.Height,
		scaleX: 1, scaleY: 1, angle: math.Mod(f.Angle, 360), opacity: 1,
		strokeWidth: f.StrokeWidth, rx: f.Rx,
		x1: f.X1, y1: f.Y1, x2: f.X2, y2: f.Y2,
	}
	if f.ScaleX != nil {
		o.scaleX = math.Abs(*f.ScaleX)
	}
	if f.ScaleY != nil {
		o.scaleY = math.Abs(*f.ScaleY)
	}
	if f.Opacity != nil {
		o.opacity = math.Max(0, math.Min(1, *f.Opacity))
	}
	if !finite(o.left, o.top, o.width, o.height, o.scaleX, o.scaleY, o.angle, o.strokeWidth, o.rx, o.x1, o.y1, o.x2, o.y2) {
		return o, false, fmt.Errorf("has invalid coordinates")
	}
	if o.width < 0 || o.height < 0 || o.strokeWidth < 0 || o.scaleX > 100 || o.scaleY > 100 {
		return o, false, fmt.Errorf("has invalid dimensions")
	}
	if o.originX, err = origin(f.OriginX, "left", "center", "right"); err != nil {
		return o, false, err
	}
	if o.originY, err = origin(f.OriginY, "top", "center", "bottom"); err != nil {
		return o, false, err
	}
	if o.fill, ok = colorField(f.Fill); !ok {
		return o, false, fmt.Errorf("has an invalid fill color")
	}
	if o.stroke, ok = colorField(f.Stroke); !ok {
		return o, false, fmt.Errorf("has an invalid stroke color")
	}

	switch kind {
	case kindText:
		if utf8.RuneCountInString(f.Text) > MaxTextRunes {
			return o, false, fmt.Errorf("text is too long")
		}
		o.text = f.Text
		o.fontSize = f.FontSize
		if o.fontSize == 0 {
			o.fontSize = 40 // valor por defecto de Fabric
		}
		if !(o.fontSize >= 1 && o.fontSize <= MaxFontSize) {
			return o, false, fmt.Errorf("fontSize must be between 1 and 400")
		}
		o.bold = isBold(f.FontWeight)
		o.align = strings.ToLower(f.TextAlign)
		o.lineHeight = f.LineHeight
		if !(o.lineHeight > 0 && o.lineHeight <= 10) {
			o.lineHeight = 1.16
		}
		o.wrap = strings.EqualFold(f.Type, "textbox")
		if f.WordWrap != nil {
			o.wrap = *f.WordWrap
		}
		o.autoFit = f.AutoFit
		if o.fill == nil {
			o.fill = &color.RGBA{0, 0, 0, 255}
		}
	case kindImage:
		if o.img, err = decodeDataImage(f.Src); err != nil {
			return o, false, err
		}
		if o.width == 0 || o.height == 0 {
			b := o.img.Bounds()
			o.width, o.height = float64(b.Dx()), float64(b.Dy())
		}
	case kindBarcode:
		o.format = labeling.BarcodeFormat(strings.ToLower(f.Format))
		if !o.format.Valid() {
			return o, false, fmt.Errorf("unsupported barcode format")
		}
		if len(f.Data) > labeling.MaxQRBytes {
			return o, false, fmt.Errorf("barcode data is too long")
		}
		o.data = f.Data
	case kindLine:
		if o.width == 0 {
			o.width = math.Abs(o.x2 - o.x1)
		}
		if o.height == 0 {
			o.height = math.Abs(o.y2 - o.y1)
		}
		if o.stroke == nil {
			o.stroke = &color.RGBA{0, 0, 0, 255}
		}
		if o.strokeWidth == 0 {
			o.strokeWidth = 1
		}
	}
	return o, false, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// origin traduce originX/originY (texto o número) a fracción del tamaño.
func origin(raw json.RawMessage, start, middle, end string) (float64, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		switch strings.ToLower(s) {
		case start, "":
			return 0, nil
		case middle:
			return 0.5, nil
		case end:
			return 1, nil
		}
		return 0, fmt.Errorf("has an invalid origin")
	}
	var n float64
	if json.Unmarshal(raw, &n) == nil && n >= 0 && n <= 1 {
		return n, nil
	}
	return 0, fmt.Errorf("has an invalid origin")
}

func isBold(raw json.RawMessage) bool {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		s = strings.ToLower(s)
		if s == "bold" || s == "bolder" {
			return true
		}
		n, err := strconv.Atoi(s)
		return err == nil && n >= 600
	}
	var n float64
	return json.Unmarshal(raw, &n) == nil && n >= 600
}

// colorField interpreta un color de Fabric. Devuelve (nil, true) para
// "sin color" (null, "", "transparent" o un degradado, que no se dibuja) y
// ok=false si el texto no es un color válido.
func colorField(raw json.RawMessage) (*color.RGBA, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, true
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return nil, true // degradados o patrones: no se dibujan
	}
	return parseColor(s)
}

var (
	rgbFunc = regexp.MustCompile(`^rgba?\(\s*(\d{1,3})\s*,\s*(\d{1,3})\s*,\s*(\d{1,3})\s*(?:,\s*([0-9]*\.?[0-9]+)\s*)?\)$`)
	named   = map[string]color.RGBA{
		"black": {0, 0, 0, 255}, "white": {255, 255, 255, 255}, "red": {255, 0, 0, 255},
		"green": {0, 128, 0, 255}, "blue": {0, 0, 255, 255}, "gray": {128, 128, 128, 255},
		"grey": {128, 128, 128, 255}, "yellow": {255, 255, 0, 255}, "orange": {255, 165, 0, 255},
	}
)

func parseColor(s string) (*color.RGBA, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || s == "transparent" || s == "none" {
		return nil, true
	}
	if c, ok := named[s]; ok {
		return &c, true
	}
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		if len(hex) == 3 || len(hex) == 4 {
			var b strings.Builder
			for _, r := range hex {
				b.WriteRune(r)
				b.WriteRune(r)
			}
			hex = b.String()
		}
		if len(hex) != 6 && len(hex) != 8 {
			return nil, false
		}
		if len(hex) == 6 {
			hex += "ff"
		}
		var ch [4]uint8
		for i := range ch {
			n, err := strconv.ParseUint(hex[2*i:2*i+2], 16, 8)
			if err != nil {
				return nil, false
			}
			ch[i] = clamp8(uint32(n))
		}
		return premultiply(color.RGBA{R: ch[0], G: ch[1], B: ch[2], A: ch[3]}), true
	}
	if m := rgbFunc.FindStringSubmatch(s); m != nil {
		var ch [3]uint8
		for i := range 3 {
			n, err := strconv.ParseUint(m[i+1], 10, 8)
			if err != nil {
				return nil, false
			}
			ch[i] = clamp8(uint32(n))
		}
		a := 1.0
		if m[4] != "" {
			a, _ = strconv.ParseFloat(m[4], 64)
			a = math.Max(0, math.Min(1, a))
		}
		return premultiply(color.RGBA{ch[0], ch[1], ch[2], uint8(math.Round(a * 255))}), true
	}
	return nil, false
}

// premultiply convierte un color no premultiplicado al formato de color.RGBA.
func premultiply(c color.RGBA) *color.RGBA {
	if c.A == 255 {
		return &c
	}
	f := float64(c.A) / 255
	return &color.RGBA{uint8(float64(c.R) * f), uint8(float64(c.G) * f), uint8(float64(c.B) * f), c.A}
}

var dataImageRe = regexp.MustCompile(`^data:image/(png|jpeg|jpg|gif);base64,`)

// decodeDataImage acepta solo imágenes raster embebidas como data URL
// (nunca URLs remotas: el render no hace peticiones de red) de hasta 512 KB.
func decodeDataImage(src string) (image.Image, error) {
	m := dataImageRe.FindString(src)
	if m == "" {
		return nil, fmt.Errorf("image src must be a PNG, JPEG or GIF data URL")
	}
	payload := src[len(m):]
	if base64.StdEncoding.DecodedLen(len(payload)) > media.MaxLabelImageBytes+3 {
		return nil, fmt.Errorf("embedded image exceeds 512 KB")
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(data) > media.MaxLabelImageBytes {
		return nil, fmt.Errorf("embedded image is invalid or exceeds 512 KB")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxEmbeddedPixels || cfg.Height > MaxEmbeddedPixels {
		return nil, fmt.Errorf("embedded image is invalid or too large")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("embedded image is invalid")
	}
	return img, nil
}
