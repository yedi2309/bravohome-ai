// Package imaging genera miniaturas de imágenes: decodifica JPEG, PNG, GIF,
// BMP, TIFF, WebP, AVIF, HEIC y JPEG XL sin CGO, aplica la orientación EXIF
// y reduce la imagen con un filtro Catmull-Rom.
package imaging

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // registra GIF
	"image/jpeg"
	"image/png"
	"io"

	_ "github.com/gen2brain/avif"   // registra AVIF (WebAssembly, sin CGO)
	_ "github.com/gen2brain/heic"   // registra HEIC/HEIF
	_ "github.com/gen2brain/jpegxl" // registra JPEG XL
	_ "golang.org/x/image/bmp"      // registra BMP
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff" // registra TIFF
	_ "golang.org/x/image/webp" // registra WebP

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
)

// MaxPixels acota los píxeles totales de la imagen de origen. Junto con el
// límite de 10.000 px por lado evita que una imagen pequeña en disco se
// expanda a gigabytes en memoria (decompression bomb).
const MaxPixels = 64_000_000

// jpegQuality es la calidad de las miniaturas sin transparencia.
const jpegQuality = 85

// ErrUnsupported indica un formato que no se sabe decodificar.
var ErrUnsupported = errors.New("imaging: unsupported image format")

// Processor implementa out.ImageProcessor.
type Processor struct{}

var _ out.ImageProcessor = Processor{}

// Thumbnail lee como máximo media.MaxThumbnailSource bytes, comprueba las
// dimensiones antes de decodificar y devuelve un JPEG (o PNG si la imagen
// tiene transparencia) que cabe en maxW x maxH.
func (Processor) Thumbnail(r io.Reader, mime string, maxW, maxH int) ([]byte, string, error) {
	if !media.IsThumbnailable(mime) {
		return nil, "", ErrUnsupported
	}
	if maxW <= 0 || maxH <= 0 {
		return nil, "", domain.NewValidation("size", "thumbnail size must be positive")
	}
	data, err := io.ReadAll(io.LimitReader(r, media.MaxThumbnailSource+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > media.MaxThumbnailSource {
		return nil, "", out.ErrTooLarge
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	if err := CheckDimensions(cfg.Width, cfg.Height); err != nil {
		return nil, "", err
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	orientation := JPEGOrientation(data)
	if orientation >= 5 { // la imagen se girará 90°: se ajusta a la caja traspuesta
		maxW, maxH = maxH, maxW
	}
	thumb := Orient(resize(src, maxW, maxH), orientation)
	var buf bytes.Buffer
	if opaque(thumb) {
		err = jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: jpegQuality})
		return buf.Bytes(), "image/jpeg", err
	}
	err = png.Encode(&buf, thumb)
	return buf.Bytes(), "image/png", err
}

// CheckDimensions aplica los límites de tamaño de imagen.
func CheckDimensions(w, h int) error {
	if w <= 0 || h <= 0 || w > media.MaxImageDimension || h > media.MaxImageDimension || w*h > MaxPixels {
		return domain.NewValidation("file", "image dimensions exceed the allowed limits")
	}
	return nil
}

// resize reduce src para caber en maxW x maxH conservando la proporción.
// Nunca amplía.
func resize(src image.Image, maxW, maxH int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxW && h <= maxH {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
		return dst
	}
	scale := min(float64(maxW)/float64(w), float64(maxH)/float64(h))
	nw, nh := max(1, int(float64(w)*scale+0.5)), max(1, int(float64(h)*scale+0.5))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

// Orient aplica una orientación EXIF (1..8) a img.
func Orient(img image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2: // espejo horizontal
				dx, dy = w-1-x, y
			case 3: // 180°
				dx, dy = w-1-x, h-1-y
			case 4: // espejo vertical
				dx, dy = x, h-1-y
			case 5: // traspuesta
				dx, dy = y, x
			case 6: // 90° horario
				dx, dy = h-1-y, x
			case 7: // transversa
				dx, dy = h-1-y, w-1-x
			case 8: // 90° antihorario
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

// opaque indica si la imagen no tiene píxeles transparentes.
func opaque(img image.Image) bool {
	if o, ok := img.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0xffff {
				return false
			}
		}
	}
	return true
}
