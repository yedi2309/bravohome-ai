// Package iconify implementa out.IconFetcher: descarga el SVG de un icono de
// api.iconify.design con la guardia SSRF y un límite de 256 KiB. El SVG se
// sanea después en el caso de uso con out.SVGSanitizer.
package iconify

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/outbound/webfetch"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/out"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
)

// DefaultBaseURL es la API pública de Iconify.
const DefaultBaseURL = "https://api.iconify.design"

// nameRe coincide con prefijos y nombres de Iconify (vo.IconRef).
var nameRe = regexp.MustCompile(`^[a-z0-9]+(?:[-_][a-z0-9]+)*$`)

// Fetcher implementa out.IconFetcher.
type Fetcher struct {
	Web     *webfetch.Fetcher
	BaseURL string
}

var _ out.IconFetcher = (*Fetcher)(nil)

// FetchIconify descarga {base}/{prefix}/{name}.svg. Un icono inexistente es
// un error de validación; cualquier otro fallo, out.ErrUpstream.
func (f *Fetcher) FetchIconify(ctx context.Context, prefix, name string) ([]byte, error) {
	if !nameRe.MatchString(prefix) || !nameRe.MatchString(name) {
		return nil, domain.NewValidation("iconify", "must be prefix:name")
	}
	base := f.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	u := strings.TrimRight(base, "/") + "/" + url.PathEscape(prefix) + "/" + url.PathEscape(name) + ".svg"
	body, _, err := f.Web.Get(ctx, u, media.MaxIconifySVGBytes, "image/svg+xml")
	if err != nil {
		var se *webfetch.StatusError
		switch {
		case errors.As(err, &se) && se.Code == http.StatusNotFound:
			return nil, domain.NewValidation("iconify", "icon does not exist")
		case errors.Is(err, out.ErrTooLarge):
			return nil, domain.NewValidation("iconify", "icon exceeds 256 KiB")
		case ctx.Err() != nil:
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: iconify", out.ErrUpstream)
	}
	// Iconify responde 200 con el texto "404" para iconos desconocidos.
	if !bytes.Contains(bytes.ToLower(body[:min(len(body), 512)]), []byte("<svg")) {
		return nil, domain.NewValidation("iconify", "icon does not exist")
	}
	return body, nil
}
