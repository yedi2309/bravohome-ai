package imaging_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/imaging"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
)

func solid(w, h int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	return img
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// withOrientation inserta un segmento APP1 Exif con la orientación dada.
func withOrientation(jpg []byte, o uint16, order binary.ByteOrder) []byte {
	tiff := make([]byte, 26)
	if order == binary.LittleEndian {
		copy(tiff, "II")
	} else {
		copy(tiff, "MM")
	}
	order.PutUint16(tiff[2:], 42)
	order.PutUint32(tiff[4:], 8)
	order.PutUint16(tiff[8:], 1)       // una entrada
	order.PutUint16(tiff[10:], 0x0112) // Orientation
	order.PutUint16(tiff[12:], 3)      // SHORT
	order.PutUint32(tiff[14:], 1)
	order.PutUint16(tiff[18:], o)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	out := append([]byte{}, jpg[:2]...)
	out = append(out, seg...)
	out = append(out, payload...)
	return append(out, jpg[2:]...)
}

func TestJPEGOrientation(t *testing.T) {
	base := encodeJPEG(t, solid(4, 2, color.White))
	if imaging.JPEGOrientation(base) != 1 {
		t.Fatal("no exif means orientation 1")
	}
	for _, o := range []uint16{3, 6, 8} {
		for _, bo := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
			if got := imaging.JPEGOrientation(withOrientation(base, o, bo)); got != int(o) {
				t.Errorf("orientation %d (%v) = %d", o, bo, got)
			}
		}
	}
	if imaging.JPEGOrientation(withOrientation(base, 42, binary.BigEndian)) != 1 {
		t.Fatal("invalid orientation falls back to 1")
	}
	for _, junk := range [][]byte{nil, {0xFF}, {0xFF, 0xD8, 0xFF, 0xE1, 0xFF, 0xFF}, []byte("not a jpeg")} {
		if imaging.JPEGOrientation(junk) != 1 {
			t.Fatalf("junk %v", junk)
		}
	}
}

func TestOrient(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(0, 0, color.RGBA{R: 255, A: 255}) // rojo a la izquierda
	img.Set(1, 0, color.RGBA{B: 255, A: 255})
	r6 := imaging.Orient(img, 6) // 90° horario: rojo arriba
	if b := r6.Bounds(); b.Dx() != 1 || b.Dy() != 2 {
		t.Fatalf("rotated bounds %v", b)
	}
	if r, _, _, _ := r6.At(0, 0).RGBA(); r != 0xffff {
		t.Fatal("orientation 6 puts the left edge on top")
	}
	r3 := imaging.Orient(img, 3)
	if _, _, b, _ := r3.At(0, 0).RGBA(); b != 0xffff {
		t.Fatal("orientation 3 rotates 180°")
	}
	if imaging.Orient(img, 1) != image.Image(img) {
		t.Fatal("orientation 1 is the identity")
	}
}

func TestThumbnailResizesAndRotates(t *testing.T) {
	jpg := withOrientation(encodeJPEG(t, solid(1200, 600, color.RGBA{R: 200, G: 100, B: 50, A: 255})), 6, binary.BigEndian)
	data, mime, err := imaging.Processor{}.Thumbnail(bytes.NewReader(jpg), "image/jpeg", 500, 500)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || mime != "image/jpeg" {
		t.Fatalf("thumbnail must be a JPEG: %v %s", err, mime)
	}
	if cfg.Width != 250 || cfg.Height != 500 {
		t.Fatalf("rotated thumbnail is %dx%d, want 250x500", cfg.Width, cfg.Height)
	}
}

func TestThumbnailKeepsTransparencyAsPNG(t *testing.T) {
	var buf bytes.Buffer
	_ = png.Encode(&buf, solid(40, 20, color.RGBA{A: 0}))
	data, mime, err := imaging.Processor{}.Thumbnail(&buf, "image/png", 500, 500)
	if err != nil || mime != "image/png" {
		t.Fatalf("%v %s", err, mime)
	}
	cfg, _ := png.DecodeConfig(bytes.NewReader(data))
	if cfg.Width != 40 || cfg.Height != 20 {
		t.Fatal("small images are never upscaled")
	}
}

func TestThumbnailRejectsHugeDimensionsWithoutDecoding(t *testing.T) {
	// Cabecera PNG de 20000x20000 (decompression bomb): basta DecodeConfig.
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1, 1)))
	b := buf.Bytes()
	binary.BigEndian.PutUint32(b[16:], 20000)
	binary.BigEndian.PutUint32(b[20:], 20000)
	binary.BigEndian.PutUint32(b[29:], crc32.ChecksumIEEE(b[12:29])) // CRC del chunk IHDR
	_, _, err := imaging.Processor{}.Thumbnail(bytes.NewReader(b), "image/png", 500, 500)
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("want validation error, got %v", err)
	}
	if imaging.CheckDimensions(10000, 6000) != nil || imaging.CheckDimensions(10001, 10) == nil || imaging.CheckDimensions(9000, 9000) == nil {
		t.Fatal("dimension limits: 10,000 px per side and 64 MP")
	}
}

func TestThumbnailRejectsUnsupported(t *testing.T) {
	for _, c := range []struct{ mime, data string }{
		{"image/svg+xml", "<svg/>"},
		{"application/pdf", "%PDF"},
		{"image/jpeg", "<html>not an image</html>"},
	} {
		if _, _, err := (imaging.Processor{}).Thumbnail(bytes.NewReader([]byte(c.data)), c.mime, 10, 10); err == nil {
			t.Errorf("%s must be rejected", c.mime)
		}
	}
}

func FuzzJPEGOrientation(f *testing.F) {
	f.Add([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x08, 'E', 'x', 'i', 'f', 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		if o := imaging.JPEGOrientation(b); o < 1 || o > 8 {
			t.Fatalf("orientation %d out of range", o)
		}
	})
}
