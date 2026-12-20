// Package webfetch descarga recursos de URLs de terceros (fotos sugeridas
// por la IA, imágenes de fuentes de códigos de barras y páginas de producto)
// con un cliente protegido por la guardia SSRF, límites de tamaño y
// comprobación del tipo por contenido.
package webfetch

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
)

// Límites de descarga.
const (
	MaxPageBytes = 2 << 20
	MaxURLLength = 2048
	// MaxPageImages acota las imágenes candidatas extraídas de una página.
	MaxPageImages = 3
)

// DefaultUserAgent identifica al cliente sin datos de la instancia.
const DefaultUserAgent = "BravoHome/1.0 (+https://github.com/yedi2309/bravohome-ai)"

// ErrRejected indica una respuesta que no cumple las reglas (estado,
// tipo o tamaño); se prueba el siguiente candidato.
var ErrRejected = errors.New("webfetch: response rejected")

// StatusError es una respuesta con estado distinto de 200.
type StatusError struct{ Code int }

func (e *StatusError) Error() string { return fmt.Sprintf("webfetch: status %d", e.Code) }

// Is hace que errors.Is(err, ErrRejected) sea cierto.
func (e *StatusError) Is(target error) bool { return target == ErrRejected }

// Fetcher descarga con un cliente creado por security.Guard.HTTPClient,
// que aplica publicOnlyDialer y RedirectGuard.
type Fetcher struct {
	Client    *http.Client
	UserAgent string
	// HTTPSOnly rechaza URLs http:// (imágenes de códigos de barras).
	HTTPSOnly bool
}

// SafeURL valida una URL de un tercero: http(s), con host, sin
// credenciales y de longitud acotada. No resuelve DNS: eso lo hace la
// guardia al conectar.
func SafeURL(raw string) (*url.URL, bool) {
	if raw == "" || len(raw) > MaxURLLength {
		return nil, false
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, false
	}
	return u, true
}

// Get descarga raw (estado 200) leyendo como mucho limit bytes; si la
// respuesta es mayor devuelve out.ErrTooLarge.
func (f *Fetcher) Get(ctx context.Context, raw string, limit int64, accept string) ([]byte, string, error) {
	u, ok := SafeURL(raw)
	if !ok || (f.HTTPSOnly && u.Scheme != "https") {
		return nil, "", fmt.Errorf("%w: unsafe url", ErrRejected)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	ua := f.UserAgent
	if ua == "" {
		ua = DefaultUserAgent
	}
	req.Header.Set("User-Agent", ua)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, "", &StatusError{Code: resp.StatusCode}
	}
	if resp.ContentLength > limit {
		return nil, "", out.ErrTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(body)) > limit {
		return nil, "", out.ErrTooLarge
	}
	return body, resp.Header.Get("Content-Type"), nil
}

// Image descarga una foto y la devuelve como data URL. El tipo se decide
// por contenido; solo se aceptan imágenes raster (nunca SVG) de 5 KB a
// 8 MB (media.IsAcceptableFetchedImage).
func (f *Fetcher) Image(ctx context.Context, raw string) (*dto.AIImage, error) {
	return f.ImageLimit(ctx, raw, media.MaxFetchedImageBytes)
}

// ImageLimit es Image con un tamaño máximo menor (búsqueda de fotos, que
// descarga varias a la vez).
func (f *Fetcher) ImageLimit(ctx context.Context, raw string, limit int64) (*dto.AIImage, error) {
	limit = min(limit, media.MaxFetchedImageBytes)
	body, _, err := f.Get(ctx, raw, limit, "image/avif,image/webp,image/png,image/jpeg,image/*;q=0.8")
	if err != nil {
		return nil, err
	}
	mime := http.DetectContentType(body)
	if !media.IsAcceptableFetchedImage(mime, int64(len(body))) {
		return nil, fmt.Errorf("%w: not an acceptable image", ErrRejected)
	}
	return &dto.AIImage{
		DataURL: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(body),
		Source:  raw,
	}, nil
}

// PageImages descarga una página HTML (como mucho 2 MB) y devuelve las
// imágenes que declara: og:image, og:image:secure_url, twitter:image y la
// foto principal de Amazon (landingImage).
func (f *Fetcher) PageImages(ctx context.Context, raw string) ([]string, error) {
	body, ctype, err := f.Get(ctx, raw, MaxPageBytes, "text/html,application/xhtml+xml")
	if err != nil {
		return nil, err
	}
	if ct := strings.ToLower(ctype); ct != "" && !strings.Contains(ct, "html") {
		return nil, fmt.Errorf("%w: not html", ErrRejected)
	}
	base, _ := url.Parse(raw)
	return ExtractImages(body, base), nil
}

// imageMeta son las metaetiquetas de imagen reconocidas.
var imageMeta = map[string]bool{"og:image": true, "og:image:secure_url": true, "og:image:url": true, "twitter:image": true, "twitter:image:src": true}

// ExtractImages analiza el HTML con el tokenizador (sin ejecutar nada) y
// devuelve hasta MaxPageImages URLs absolutas y seguras, sin repetir.
func ExtractImages(page []byte, base *url.URL) []string {
	var found []string
	seen := map[string]bool{}
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || len(found) >= MaxPageImages {
			return
		}
		ref, err := url.Parse(v)
		if err != nil {
			return
		}
		if base != nil {
			ref = base.ResolveReference(ref)
		}
		s := ref.String()
		if _, ok := SafeURL(s); ok && !seen[s] {
			seen[s] = true
			found = append(found, s)
		}
	}
	z := html.NewTokenizer(bytes.NewReader(page))
	for len(found) < MaxPageImages {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			continue
		}
		name, hasAttr := z.TagName()
		if !hasAttr {
			continue
		}
		attrs := map[string]string{}
		for {
			k, v, more := z.TagAttr()
			attrs[string(k)] = string(v)
			if !more {
				break
			}
		}
		switch string(name) {
		case "meta":
			key := strings.ToLower(attrs["property"])
			if key == "" {
				key = strings.ToLower(attrs["name"])
			}
			if imageMeta[key] {
				add(attrs["content"])
			}
		case "img":
			if attrs["id"] == "landingImage" {
				if v := attrs["data-old-hires"]; v != "" {
					add(v)
				} else {
					add(attrs["src"])
				}
			}
		}
	}
	return found
}
