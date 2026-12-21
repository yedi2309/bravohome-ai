package imagesearch

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/gif"  // registra GIF para leer sus dimensiones
	_ "image/jpeg" // registra JPEG
	_ "image/png"  // registra PNG
	"math"
	"slices"
	"strings"

	_ "golang.org/x/image/webp" // registra WebP

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
)

// frameRatios son las proporciones (ancho/alto) de los marcos donde la SPA
// muestra las fotos: tarjetas y galería de escritorio (4:3) y galería en
// móvil (1:1). Una foto con esas proporciones llena el marco sin bandas.
var frameRatios = []float64{4.0 / 3.0, 1}

// Umbrales de la distancia logarítmica |ln(r/marco)| al marco más cercano.
// fitGood admite ~±16 % (p. ej. 3:2 o 5:4 frente a 4:3); fitFair ~±57 %
// (16:9, 2:3). Más allá quedan las panorámicas y las muy verticales.
const (
	fitGood = 0.15
	fitFair = 0.45
)

// Grupos de encaje: menor es mejor. Una foto cuyas dimensiones no se
// pueden leer (AVIF, SVG rasterizado...) va con las intermedias.
const (
	fitBucketGood = iota
	fitBucketFair
	fitBucketPoor
)

// fitBucket clasifica unas dimensiones según su encaje en los marcos.
func fitBucket(w, h int) int {
	if w <= 0 || h <= 0 {
		return fitBucketFair
	}
	r := float64(w) / float64(h)
	best := math.Inf(1)
	for _, f := range frameRatios {
		best = min(best, math.Abs(math.Log(r/f)))
	}
	switch {
	case best <= fitGood:
		return fitBucketGood
	case best <= fitFair:
		return fitBucketFair
	default:
		return fitBucketPoor
	}
}

// headerBytes basta para la cabecera de JPEG (con EXIF), PNG, GIF y WebP.
const headerBytes = 256 << 10

// dataURLSize lee las dimensiones de un data URL en base64 decodificando
// solo su principio; 0x0 si no se reconoce.
func dataURLSize(dataURL string) (w, h int) {
	_, b64, ok := strings.Cut(dataURL, ";base64,")
	if !ok {
		return 0, 0
	}
	if n := base64.StdEncoding.EncodedLen(headerBytes); len(b64) > n {
		b64 = b64[:n]
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return 0, 0
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

// ranked es una foto descargada con su grupo de encaje.
type ranked struct {
	candidate dto.ImageCandidate
	bucket    int
}

// rankByFit ordena de forma estable por grupo de encaje: dentro de cada
// grupo se conserva el orden de relevancia de los proveedores.
func rankByFit(rs []ranked) {
	slices.SortStableFunc(rs, func(a, b ranked) int { return a.bucket - b.bucket })
}
