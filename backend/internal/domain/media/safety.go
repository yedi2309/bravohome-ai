package media

import "strings"

// Límites de recursos para imágenes e iconos (OWASP API4).
const (
	MaxAIImageBytes        = 8 << 20   // foto para picture-lookup
	MinFetchedImageBytes   = 5 << 10   // foto sugerida por IA: mínimo 5 KB
	MaxFetchedImageBytes   = 8 << 20   // foto sugerida por IA: máximo 8 MB
	MaxThumbnailSource     = 100 << 20 // fichero de origen de miniatura
	MaxImageDimension      = 10000     // píxeles por lado
	MaxIconUploadBytes     = 1 << 20   // icono subido
	MaxIconifySVGBytes     = 256 << 10 // SVG descargado de Iconify
	MaxLabelImageBytes     = 512 << 10 // imagen embebida en etiqueta
	MaxLabelTemplateImport = 4 << 20   // JSON de plantilla importado
)

// inlineSafe son los tipos que se pueden servir con Content-Disposition
// inline. SVG, HTML, XML y JavaScript se sirven siempre como descarga y con
// CSP sandbox, porque pueden ejecutar scripts en el origen de la aplicación.
var inlineSafe = map[string]bool{
	"image/jpeg":      true,
	"image/png":       true,
	"image/gif":       true,
	"image/webp":      true,
	"image/avif":      true,
	"image/bmp":       true,
	"application/pdf": true,
}

// thumbnailable son los formatos que el worker de miniaturas sabe decodificar.
var thumbnailable = map[string]bool{
	"image/jpeg": true, "image/png": true, "image/gif": true, "image/bmp": true,
	"image/tiff": true, "image/webp": true, "image/avif": true,
	"image/heic": true, "image/heif": true, "image/jxl": true,
}

// iconMime son los tipos admitidos para iconos de ubicación subidos.
var iconMime = map[string]string{
	"image/svg+xml": "svg",
	"image/png":     "png",
	"image/jpeg":    "jpg",
	"image/webp":    "webp",
	"image/gif":     "gif",
}

func baseMime(mime string) string {
	mime, _, _ = strings.Cut(mime, ";")
	return strings.ToLower(strings.TrimSpace(mime))
}

// IsInlineSafe indica si mime puede mostrarse inline en el navegador.
func IsInlineSafe(mime string) bool { return inlineSafe[baseMime(mime)] }

// IsThumbnailable indica si se puede generar miniatura para mime.
func IsThumbnailable(mime string) bool { return thumbnailable[baseMime(mime)] }

// IconExtension devuelve la extensión de fichero para un icono de tipo mime.
func IconExtension(mime string) (string, bool) {
	ext, ok := iconMime[baseMime(mime)]
	return ext, ok
}

// IsAcceptableFetchedImage aplica las reglas a una foto descargada por la IA:
// imagen raster (nunca SVG) de 5 KB a 8 MB.
func IsAcceptableFetchedImage(mime string, size int64) bool {
	m := baseMime(mime)
	if !strings.HasPrefix(m, "image/") || m == "image/svg+xml" {
		return false
	}
	return size >= MinFetchedImageBytes && size <= MaxFetchedImageBytes
}

// dangerousMime son tipos que un navegador podría ejecutar.
var dangerousMime = []string{"html", "xml", "javascript", "ecmascript", "svg"}

// ResolveMime decide el tipo MIME que se guarda para un fichero subido. Manda
// el tipo detectado por contenido (sniffed); el declarado por el cliente solo
// se usa si la detección no fue concluyente y no es un tipo ejecutable en el
// navegador. Así un HTML que dice ser image/png se guarda como text/html y
// nunca se sirve inline.
func ResolveMime(sniffed, declared string) string {
	s, d := baseMime(sniffed), baseMime(declared)
	if s == "" {
		s = "application/octet-stream"
	}
	if s != "application/octet-stream" || d == "" || !strings.Contains(d, "/") || len(d) > 127 {
		return s
	}
	for _, bad := range dangerousMime {
		if strings.Contains(d, bad) {
			return s
		}
	}
	if IsInlineSafe(d) {
		// Una imagen o PDF real se habría detectado: no se confía en la
		// declaración para servirlo inline.
		return s
	}
	return d
}
