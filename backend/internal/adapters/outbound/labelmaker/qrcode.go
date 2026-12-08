package labelmaker

import (
	"bytes"
	"image"
	"image/jpeg"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"
	"golang.org/x/image/draw"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/labeling"
)

// Tamaño objetivo del QR de GET /api/v1/qrcode y zona de silencio.
const (
	qrTargetPx   = 512
	qrQuietZone  = 4
	logoFraction = 0.22 // < 30 % de corrección H, con margen
)

// QRCode genera un QR (corrección H) en JPEG con el logo de BravoHome en el
// centro. El logo tapa menos del 5 % de los módulos, que la corrección H
// (30 %) recupera.
func (r *Renderer) QRCode(data string) (dto.RenderedLabel, error) {
	if data == "" || len(data) > labeling.MaxQRBytes {
		return dto.RenderedLabel{}, domain.NewValidation("data", "must be between 1 and 2048 bytes")
	}
	bc, err := qr.Encode(data, qr.H, qr.Auto)
	if err != nil {
		return dto.RenderedLabel{}, domain.NewValidation("data", "cannot be encoded as a QR code")
	}
	m := bc.Bounds().Dx()
	px := max(1, qrTargetPx/(m+2*qrQuietZone))
	side := m * px
	scaled, err := barcode.Scale(bc, side, side)
	if err != nil {
		return dto.RenderedLabel{}, err
	}
	full := (m + 2*qrQuietZone) * px
	img := image.NewRGBA(image.Rect(0, 0, full, full))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	q := qrQuietZone * px
	draw.Draw(img, image.Rect(q, q, q+side, q+side), scaled, scaled.Bounds().Min, draw.Over)
	drawLogo(img, int(float64(side)*logoFraction))

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 92}); err != nil {
		return dto.RenderedLabel{}, err
	}
	return dto.RenderedLabel{MimeType: "image/jpeg", Data: buf.Bytes()}, nil
}

// drawLogo dibuja en el centro un mosaico redondeado con una casa.
func drawLogo(img *image.RGBA, size int) {
	if size < 8 {
		return
	}
	c := img.Bounds().Dx() / 2
	pad := size / 8
	outer := image.Rect(c-size/2-pad, c-size/2-pad, c+size/2+pad, c+size/2+pad)
	drawRect(img.SubImage(outer).(*image.RGBA), &white, nil, 0, float64(size)/4)
	tile := image.Rect(c-size/2, c-size/2, c+size/2, c+size/2)
	drawRect(img.SubImage(tile).(*image.RGBA), &brandColor, nil, 0, float64(size)/5)
	// Casa: tejado triangular y cuerpo con puerta.
	s := float64(size)
	x0, y0 := float64(tile.Min.X), float64(tile.Min.Y)
	for py := tile.Min.Y; py < tile.Max.Y; py++ {
		for px := tile.Min.X; px < tile.Max.X; px++ {
			x, y := (float64(px)-x0+0.5)/s, (float64(py)-y0+0.5)/s
			roof := y >= 0.22 && y <= 0.5 && abs(x-0.5) <= (y-0.22)*1.25
			body := x >= 0.3 && x <= 0.7 && y >= 0.48 && y <= 0.78
			door := x >= 0.45 && x <= 0.55 && y >= 0.6 && y <= 0.78
			if (roof || body) && !door {
				img.SetRGBA(px, py, white)
			}
		}
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
